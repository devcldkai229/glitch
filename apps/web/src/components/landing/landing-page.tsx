import { CommunityControlSection } from "@/components/landing/community-control-section";
import { FinalCtaSection } from "@/components/landing/final-cta-section";
import { FutureCapabilitiesSection } from "@/components/landing/future-capabilities-section";
import { GlobalConnectionSection } from "@/components/landing/global-connection-section";
import { HeroSection } from "@/components/landing/hero-section";
import { InterestDiscoverySection } from "@/components/landing/interest-discovery-section";
import { MarketingFooter } from "@/components/landing/marketing-footer";
import { MarketingNavbar } from "@/components/landing/marketing-navbar";
import { ProductExperienceSection } from "@/components/landing/product-experience-section";

export function LandingPage() {
  return (
    <>
      <MarketingNavbar />
      <main>
        <HeroSection />
        <ProductExperienceSection />
        <InterestDiscoverySection />
        <CommunityControlSection />
        <GlobalConnectionSection />
        <FutureCapabilitiesSection />
        <FinalCtaSection />
      </main>
      <MarketingFooter />
    </>
  );
}
