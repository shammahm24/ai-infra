import BlogHighlight from "@/components/BlogHighlight";
import Contact from "@/components/Contact";
import DesignPartners from "@/components/DesignPartners";
import EntryPaths from "@/components/EntryPaths";
import Faq from "@/components/Faq";
import Founder from "@/components/Founder";
import Hero from "@/components/Hero";
import HowItWorks from "@/components/HowItWorks";
import MultiCloud from "@/components/MultiCloud";
import Problem from "@/components/Problem";
import ProductPreview from "@/components/ProductPreview";
import TrustControl from "@/components/TrustControl";

export default function HomePage() {
  return (
    <>
      <Hero />
      <ProductPreview />
      <Problem />
      <HowItWorks />
      <EntryPaths />
      <MultiCloud />
      <TrustControl />
      <BlogHighlight />
      <DesignPartners />
      <Founder />
      <Faq />
      <Contact />
    </>
  );
}
