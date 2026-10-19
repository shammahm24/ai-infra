import Audience from "@/components/Audience";
import Contact from "@/components/Contact";
import Hero from "@/components/Hero";
import HowItWorks from "@/components/HowItWorks";
import Problem from "@/components/Problem";
import ProductPreview from "@/components/ProductPreview";

export default function HomePage() {
  return (
    <>
      <Hero />
      <ProductPreview />
      <Problem />
      <HowItWorks />
      <Audience />
      <Contact />
    </>
  );
}
