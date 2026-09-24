import BlogHighlight from "@/components/BlogHighlight";
import Contact from "@/components/Contact";
import DesignPartners from "@/components/DesignPartners";
import Faq from "@/components/Faq";
import Founder from "@/components/Founder";
import Hero from "@/components/Hero";
import HowItWorks from "@/components/HowItWorks";
import Problem from "@/components/Problem";
import Solution from "@/components/Solution";
import Vision from "@/components/Vision";

export default function HomePage() {
  return (
    <>
      <Hero />
      <Problem />
      <Solution />
      <HowItWorks />
      <Vision />
      <BlogHighlight />
      <DesignPartners />
      <Founder />
      <Faq />
      <Contact />
    </>
  );
}
