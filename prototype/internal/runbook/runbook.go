// Package runbook turns a design into an ordered deploy plan.
//
// Steps are derived from the dependency graph by rules, not written by a model:
// resources are grouped by their deploy stage and the stages are emitted in
// dependency order, so foundation always precedes data, and data always precedes
// the compute layer that connects to it. Each step carries the commands, a
// verification command, the expected result, and a rollback.
//
// This is the artifact the demo ends on. It is what the product would eventually
// execute, shown as commands a human would run with their own credentials.
package runbook

import (
	"fmt"
	"sort"
	"strings"

	"github.com/bredwood/architectureos-prototype/internal/catalog"
	"github.com/bredwood/architectureos-prototype/internal/model"
	"github.com/bredwood/architectureos-prototype/internal/tfgen"
)

// Step is one stage of the deployment.
type Step struct {
	Order    int
	Title    string
	Purpose  string
	Commands []string
	Verify   []string
	Expect   string
	Rollback string
}

// Plan is the full ordered runbook for a design.
type Plan struct {
	DesignID string
	Provider string
	Steps    []Step
}

var stagePurpose = map[string]string{
	"foundation":    "Create the account-level foundation: network boundary, identity, secrets and registry. Nothing else can be created until these exist.",
	"data":          "Create the data stores before anything connects to them. Verifying here means a later failure cannot be a data-store failure.",
	"messaging":     "Create queues and topics, so producers and consumers have somewhere to meet.",
	"compute":       "Create the compute layer against data stores that already exist and are known good.",
	"edge":          "Put the public entry points in front of a working compute layer, so DNS and TLS are the last things to change.",
	"observability": "Turn on monitoring and log retention once there is something worth watching.",
}

type verifyCmd struct {
	Command string
	Expect  string
}

// awsTypeVerify is the check for one capability. It is preferred over the stage
// default so that, for example, an ECS design is never verified with an EKS
// command — the runbook must describe the resources the design actually creates.
var awsTypeVerify = map[string]verifyCmd{
	"compute.kubernetes":        {"aws eks describe-cluster --name $CLUSTER --query \"cluster.status\"", "status is ACTIVE"},
	"compute.container_service": {"aws ecs describe-clusters --clusters $CLUSTER --query \"clusters[].status\"", "every cluster reports ACTIVE"},
	"compute.serverless":        {"aws lambda get-function --function-name $FUNCTION --query \"Configuration.State\"", "the function state is Active"},
	"compute.vm":                {"aws ec2 describe-instance-status --instance-ids $INSTANCE --query \"InstanceStatuses[].InstanceStatus.Status\"", "every instance reports ok"},
	"compute.batch":             {"aws batch describe-compute-environments --compute-environments $ENV --query \"computeEnvironments[].status\"", "the environment status is VALID"},

	"data.relational_postgres": {"aws rds describe-db-instances --query \"DBInstances[].DBInstanceStatus\"", "every instance returns available"},
	"data.relational_mysql":    {"aws rds describe-db-clusters --query \"DBClusters[].Status\"", "every cluster returns available"},
	"data.document":            {"aws dynamodb describe-table --table-name $TABLE --query \"Table.TableStatus\"", "the table status is ACTIVE"},
	"data.cache":               {"aws elasticache describe-cache-clusters --query \"CacheClusters[].CacheClusterStatus\"", "every cache cluster returns available"},
	"data.object_storage":      {"aws s3api head-bucket --bucket $BUCKET", "the bucket exists and you own it"},

	"messaging.queue":    {"aws sqs list-queues --queue-name-prefix \"\"", "the expected queues are listed"},
	"edge.load_balancer": {"aws elb describe-load-balancers --query \"LoadBalancerDescriptions[].State.Code\"", "every load balancer is active"},
}

// awsStageVerify is the fallback for stages whose check does not depend on which
// capability is present.
var awsStageVerify = map[string]verifyCmd{
	"foundation":    {"aws ec2 describe-vpcs --query \"Vpcs[].State\"", "every VPC returns available"},
	"observability": {"aws cloudwatch describe-alarms --state-value INSUFFICIENT_DATA", "no alarms are stuck in INSUFFICIENT_DATA"},
}

// verifyFor returns the verification commands and expected result for a stage,
// preferring a capability-specific check over the stage default.
func verifyFor(stage string, resources []model.Resource) ([]string, string) {
	seen := map[string]bool{}
	var commands, expects []string

	for _, r := range resources {
		v, ok := awsTypeVerify[r.Type]
		if !ok || seen[v.Command] {
			continue
		}
		seen[v.Command] = true
		commands = append(commands, v.Command)
		expects = append(expects, v.Expect)
	}

	if len(commands) == 0 {
		if v, ok := awsStageVerify[stage]; ok {
			return []string{v.Command}, v.Expect
		}
		return nil, ""
	}
	return commands, strings.Join(expects, "; ")
}

// Build produces the ordered runbook for a design.
func Build(d model.Design, c *catalog.Catalog) Plan {
	byStage := make(map[string][]model.Resource)
	for _, r := range d.Resources {
		stage := c.Stage(r.Type)
		if stage == "external" {
			continue // external systems are not ours to deploy
		}
		byStage[stage] = append(byStage[stage], r)
	}

	plan := Plan{DesignID: d.ID, Provider: d.Provider}

	// Initialise first: nothing else runs until the working directory is set up.
	plan.Steps = append(plan.Steps, Step{
		Order:    1,
		Title:    "Initialise",
		Purpose:  "Wire up providers and download the plugin set before anything is created.",
		Commands: []string{"terraform init", "terraform validate"},
		Verify:   []string{"terraform state list"},
		Expect:   "the configuration is valid and the backend reports an empty state",
		Rollback: "rm -rf .terraform .terraform.lock.hcl",
	})

	for _, stage := range c.DeployStages {
		resources := byStage[stage]
		if len(resources) == 0 {
			continue
		}
		sort.SliceStable(resources, func(i, j int) bool { return resources[i].ID < resources[j].ID })

		var targets, destroy []string
		for _, r := range resources {
			provider := r.Provider
			if provider == "" {
				provider = d.Provider
			}
			addr, ok := tfgen.ResourceAddress(provider, r.Type, r.ID)
			if !ok {
				continue
			}
			targets = append(targets, "-target="+addr)
			destroy = append(destroy, "-target="+addr)
		}
		if len(targets) == 0 {
			continue
		}

		step := Step{
			Order:    len(plan.Steps) + 1,
			Title:    titleCase(stage),
			Purpose:  stagePurpose[stage],
			Commands: []string{"terraform apply " + strings.Join(targets, " ")},
			Rollback: "terraform destroy " + strings.Join(destroy, " "),
		}

		if d.Provider == "aws" {
			step.Verify, step.Expect = verifyFor(stage, resources)
		}
		if len(step.Verify) == 0 {
			step.Verify = []string{fmt.Sprintf("verify the %s resources with your provider CLI before continuing", stage)}
			step.Expect = "the stage's resources exist and report healthy"
		}

		plan.Steps = append(plan.Steps, step)
	}

	return plan
}

// costQualifier says how the figure was arrived at, so a ballpark is never read
// as a quote.
func costQualifier(d model.Design) string {
	qualifier := ""
	if d.Size != "" {
		qualifier = " sized " + d.Size
	}
	if d.Cost.Ballpark {
		qualifier += ", ballpark"
	}
	return qualifier
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Markdown renders the plan as a portable document — the artifact a person would
// keep next to the Terraform, and what the product would eventually execute.
func Markdown(d model.Design, plan Plan) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# Deploy runbook — design %s (%s)\n\n", d.ID, d.Name)
	fmt.Fprintf(&b, "%s\n\n", d.Summary)
	fmt.Fprintf(&b, "Provider %s, region %s. Estimated $%.0f/mo%s (list price, one region, not a quote).\n\n",
		d.Provider, d.Region, d.Cost.TotalUSDMonth, costQualifier(d))

	for _, step := range plan.Steps {
		fmt.Fprintf(&b, "## %d. %s\n\n%s\n\n", step.Order, step.Title, step.Purpose)
		fmt.Fprintf(&b, "```bash\n%s\n```\n\n", strings.Join(step.Commands, "\n"))
		if len(step.Verify) > 0 {
			fmt.Fprintf(&b, "Verify:\n\n```bash\n%s\n```\n\nExpected: %s\n\n",
				strings.Join(step.Verify, "\n"), step.Expect)
		}
		fmt.Fprintf(&b, "Rollback:\n\n```bash\n%s\n```\n\n", step.Rollback)
	}

	return b.String()
}
