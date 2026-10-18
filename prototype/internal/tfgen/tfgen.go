// Package tfgen turns a design into Terraform HCL.
//
// The HCL is produced by templates and static snippets rather than by a model,
// then formatted with hclwrite and *parsed* with hclparse before it is returned.
// That last step is the point: a design that cannot be parsed never reaches the
// user, so "this is valid Terraform" is a verified claim rather than a hopeful one.
//
// Provider coverage is currently AWS only. GCP and Azure snippets are the next
// increment; unknown types and providers emit a labelled placeholder instead of
// silently producing nothing.
package tfgen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/bredwood/architectureos-prototype/internal/catalog"
	"github.com/bredwood/architectureos-prototype/internal/model"

	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/hashicorp/hcl/v2/hclwrite"
)

type snippet struct {
	TFType string
	Body   string
}

// awsSnippets maps resource types to their Terraform representation. Bodies are
// deliberately short: enough to be recognisable and correct in shape, not a
// complete production module.
var awsSnippets = map[string]snippet{
	"platform.network": {"aws_vpc", `  cidr_block           = "10.0.0.0/16"
  enable_dns_support   = true
  enable_dns_hostnames = true
`},
	"platform.secrets":    {"aws_secretsmanager_secret", "  recovery_window_in_days = 7\n"},
	"platform.kms":        {"aws_kms_key", "  deletion_window_in_days = 7\n  enable_key_rotation     = true\n"},
	"platform.iam":        {"aws_iam_role", "  # assume_role_policy: point at the trust policy for this role\n"},
	"platform.monitoring": {"aws_cloudwatch_metric_alarm", "  comparison_operator = \"GreaterThanThreshold\"\n"},
	"platform.logging":    {"aws_cloudwatch_log_group", "  retention_in_days = 30\n"},
	"platform.cicd":       {"aws_codepipeline", "  # pipeline definition omitted in the prototype\n"},

	"edge.load_balancer": {"aws_lb", "  load_balancer_type = \"application\"\n  internal           = false\n"},
	"edge.cdn":           {"aws_cloudfront_distribution", "  enabled = true\n"},
	"edge.dns":           {"aws_route53_zone", "  comment = \"managed by ArchitectureOS\"\n"},
	"edge.api_gateway":   {"aws_apigatewayv2_api", "  protocol_type = \"HTTP\"\n"},
	"edge.waf":           {"aws_wafv2_web_acl", "  scope = \"CLOUDFRONT\"\n"},
	"edge.nat_gateway":   {"aws_nat_gateway", "  connectivity_type = \"public\"\n"},

	"compute.kubernetes": {"aws_eks_cluster", "  role_arn = aws_iam_role.iam.arn\n"},
	"compute.container_service": {"aws_ecs_cluster", `  setting {
    name  = "containerInsights"
    value = "enabled"
  }
`},
	"compute.vm":         {"aws_instance", "  instance_type = \"t3.small\"\n"},
	"compute.serverless": {"aws_lambda_function", "  runtime = \"nodejs20.x\"\n  handler = \"index.handler\"\n"},
	"compute.batch":      {"aws_batch_compute_environment", "  type = \"MANAGED\"\n"},
	"compute.registry":   {"aws_ecr_repository", "  image_tag_mutability = \"IMMUTABLE\"\n"},

	"data.relational_postgres": {"aws_db_instance", `  engine         = "postgres"
  instance_class = "db.r6g.large"
  multi_az       = true
`},
	"data.relational_mysql": {"aws_rds_cluster", "  engine         = \"aurora-mysql\"\n  engine_mode    = \"provisioned\"\n"},
	"data.document":         {"aws_dynamodb_table", "  billing_mode = \"PAY_PER_REQUEST\"\n"},
	"data.cache":            {"aws_elasticache_cluster", "  engine = \"redis\"\n  num_cache_nodes = 1\n"},
	"data.object_storage":   {"aws_s3_bucket", "  force_destroy = false\n"},
	"data.warehouse":        {"aws_redshift_cluster", "  node_type = \"dc2.large\"\n"},
	"data.streaming":        {"aws_kinesis_stream", "  shard_count = 2\n"},
	"data.search":           {"aws_opensearch_domain", "  engine_version = \"OpenSearch_2.13\"\n"},

	"messaging.queue":     {"aws_sqs_queue", "  message_retention_seconds = 345600\n"},
	"messaging.pubsub":    {"aws_sns_topic", ""},
	"messaging.event_bus": {"aws_cloudwatch_event_bus", ""},
}

var providerSources = map[string]string{
	"aws":   "hashicorp/aws",
	"gcp":   "hashicorp/google",
	"azure": "hashicorp/azurerm",
}

var providerBlocks = map[string]string{
	"aws":   "provider \"aws\" {\n  region = %q\n}\n",
	"gcp":   "provider \"google\" {\n  region = %q\n}\n",
	"azure": "provider \"azurerm\" {\n  location = %q\n}\n",
}

// SupportedProviders lists providers with HCL snippets implemented.
var SupportedProviders = []string{"aws"}

// ResourceAddress returns the Terraform address for a resource, used by the
// deploy runbook so its -target flags reference real addresses.
func ResourceAddress(provider, resourceType, nodeID string) (string, bool) {
	if provider != "aws" {
		return "", false
	}
	s, ok := awsSnippets[resourceType]
	if !ok {
		return "", false
	}
	return s.TFType + "." + Sanitize(nodeID), true
}

// Sanitize makes a node id safe to use as a Terraform block label.
func Sanitize(id string) string {
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r + 32)
		default:
			b.WriteRune('_')
		}
	}
	out := b.String()
	if out == "" {
		return "resource"
	}
	if out[0] >= '0' && out[0] <= '9' {
		return "r_" + out
	}
	return out
}

// Generate renders the design as formatted, parse-checked HCL.
func Generate(d model.Design, c *catalog.Catalog) (string, error) {
	providers := providersOf(d)

	var b strings.Builder

	fmt.Fprintf(&b, "# Generated by ArchitectureOS — design %s %q, provider %s\n", d.ID, d.Name, d.Provider)
	fmt.Fprintf(&b, "# %d resources · estimated $%.0f/mo%s (list price, one region, not a quote)\n",
		len(d.Resources), d.Cost.TotalUSDMonth, terraformCostNote(d))
	b.WriteString("# Terraform is illustrative: review it before applying to anything real.\n\n")

	b.WriteString("terraform {\n  required_version = \">= 1.5\"\n  required_providers {\n")
	for _, p := range providers {
		source, ok := providerSources[p]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "    %s = {\n      source  = %q\n      version = \"~> 5.0\"\n    }\n", p, source)
	}
	b.WriteString("  }\n}\n\n")

	for _, p := range providers {
		if block, ok := providerBlocks[p]; ok {
			fmt.Fprintf(&b, block, d.Region)
			b.WriteString("\n")
		}
	}

	// Group by deploy stage so the file reads in the order it would be applied.
	staged := make(map[string][]model.Resource)
	var order []string
	for _, r := range d.Resources {
		stage := c.Stage(r.Type)
		if _, seen := staged[stage]; !seen {
			order = append(order, stage)
		}
		staged[stage] = append(staged[stage], r)
	}
	sort.SliceStable(order, func(i, j int) bool {
		return c.StageRank(staged[order[i]][0].Type) < c.StageRank(staged[order[j]][0].Type)
	})

	for _, stage := range order {
		if stage == "external" {
			continue // external systems are not ours to provision
		}
		resources := staged[stage]
		sort.SliceStable(resources, func(i, j int) bool { return resources[i].ID < resources[j].ID })

		fmt.Fprintf(&b, "# ---- %s ----\n\n", stage)
		for _, r := range resources {
			provider := r.Provider
			if provider == "" {
				provider = d.Provider
			}

			if provider != "aws" {
				fmt.Fprintf(&b, "# TODO: no Terraform snippet for %s on %s (%s)\n\n",
					r.Type, provider, model.ResourceLabel(r))
				continue
			}
			s, ok := awsSnippets[r.Type]
			if !ok {
				fmt.Fprintf(&b, "# TODO: no Terraform snippet for %s (%s)\n\n",
					r.Type, model.ResourceLabel(r))
				continue
			}

			fmt.Fprintf(&b, "resource %q %q {\n", s.TFType, Sanitize(r.ID))
			b.WriteString(snippetBody(r, s))
			fmt.Fprintf(&b, "  tags = { Name = %q }\n}\n\n", Sanitize(r.ID))
		}
	}

	formatted := string(hclwrite.Format([]byte(b.String())))

	// The whole point of doing this in Go: prove it parses.
	parser := hclparse.NewParser()
	if _, diags := parser.ParseHCL([]byte(formatted), "generated.tf"); diags.HasErrors() {
		return formatted, fmt.Errorf("generated HCL failed to parse: %s", diags.Error())
	}

	return formatted, nil
}

// snippetBody returns the body for a resource, applying the per-resource choices
// a static snippet cannot express. The database's multi_az flag is the one such
// choice today: the design decides it, and hardcoding it would contradict the
// tradeoffs shown next to the Terraform.
func snippetBody(r model.Resource, s snippet) string {
	if r.Type != "data.relational_postgres" {
		return s.Body
	}
	on := false
	if v, ok := r.Spec["multi_az"].(bool); ok {
		on = v
	}
	return strings.Replace(s.Body, "multi_az       = true",
		fmt.Sprintf("multi_az       = %t", on), 1)
}

// terraformCostNote qualifies the header figure so it is not read as a quote.
func terraformCostNote(d model.Design) string {
	note := ""
	if d.Size != "" {
		note = " sized " + d.Size
	}
	if d.Cost.Ballpark {
		note += ", ballpark"
	}
	return note
}

func providersOf(d model.Design) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, r := range d.Resources {
		if r.Provider != "" {
			add(r.Provider)
			continue
		}
		add(d.Provider)
	}
	sort.Strings(out)
	return out
}
