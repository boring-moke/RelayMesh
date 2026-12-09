/**
 * RelayMesh v2.0.0 — Central Site Configuration
 * ============================================================================
 * Plug in your live checkout, waitlist webhook, and community URLs below.
 * Everything works cleanly out of the box on Day 1: any empty URL automatically
 * falls back to the official GitHub Discussions Early-Bird Waitlist & Releases.
 *
 * Deployment note (Zero duplicate images in Git):
 *   - GitHub Pages: handled automatically by `.github/workflows/deploy-pages.yml`
 *   - Cloudflare Pages:
 *       Build command:    mkdir -p _site/assets && cp -R site/. _site/ && cp docs/images/*.png docs/images/*.jpg _site/assets/
 *       Output directory: _site
 */

export const SITE_CONFIG = {
  brandName: "RelayMesh",
  githubRepo: "boring-moke/RelayMesh",
  releaseVersion: "2.0.0",
  masterReleaseTag: "master-v2.0.0",
  nodeReleaseTag: "node-v2.0.0",

  // --------------------------------------------------------------------------
  // 1. Live Checkout URLs (Plug in within 30 seconds when payment opens)
  // --------------------------------------------------------------------------
  // Global checkout provider (e.g. Creem.io or Paddle checkout link):
  // Example: "https://www.creem.io/payment/prod_relaymesh_pro"
  globalCheckoutUrl: "",

  // Mainland China checkout provider (e.g. 爱发电 / Afdian sponsor shop):
  // Example: "https://afdian.com/a/relaymesh"
  cnCheckoutUrl: "",

  // Optional per-plan checkout overrides (takes precedence over global/cn above).
  // Leave blank to route smoothly through the Early-Bird Pre-Order / Waitlist modal.
  planCheckoutUrls: {
    global: {
      cloud_personal: "",
      pro: "",
      team: "",
      founder_pass: "",
      dfy_setup: "",
      msp_license: "",
    },
    cn: {
      cloud_personal: "",
      pro: "",
      team: "",
      founder_pass: "",
      dfy_setup: "",
      msp_license: "",
    },
  },

  // --------------------------------------------------------------------------
  // 2. Waitlist & Pre-Order Form Webhook (Formspree / Tally / Worker)
  // --------------------------------------------------------------------------
  // Example: "https://formspree.io/f/yourFormId" or "https://tally.so/r/yourFormId"
  // When left empty, submissions save locally with a confirmation receipt code
  // and provide 1-click handoff to GitHub Discussions or clipboard copy.
  waitlistFormEndpoint: "",

  // Optional contact email fallback (RFC 2606 placeholder — replace with yours)
  contactEmail: "hello@relay.example.com",

  // --------------------------------------------------------------------------
  // 3. Community & Documentation Links
  // --------------------------------------------------------------------------
  // Leave empty to gracefully fall back to GitHub Discussions.
  discordUrl: "",
  wechatGuideUrl: "",

  // Safe RFC 2606 / RFC 5737 example values shown inside UI demo widgets
  exampleRelayHost: "relay.example.com:33000",
  exampleRelayIp: "203.0.113.10",

  // --------------------------------------------------------------------------
  // 4. Official Dual-Currency Pricing Matrix (Single Source of Truth)
  // --------------------------------------------------------------------------
  pricing: {
    founderSeatsTotal: 250,
    founderSeatsRemaining: 184,
    annualDiscountBadge: { en: "Save up to 28%", zh: "年付最高省 28%" },
    plans: {
      community: {
        usd: { monthly: 0, annualTotal: 0 },
        cny: { monthly: 0, annualTotal: 0 },
      },
      cloud_personal: {
        usd: { monthly: 5.9, annualTotal: 49 },
        cny: { monthly: 19, annualTotal: 149 },
      },
      pro: {
        usd: { monthly: 14.9, annualTotal: 139 },
        cny: { monthly: 49, annualTotal: 399 },
      },
      team: {
        usd: { monthly: 39, annualTotal: 369 },
        cny: { monthly: 149, annualTotal: 1299 },
      },
    },
    specialOffers: {
      founder_pass: {
        usd: "$59",
        cny: "¥299",
      },
      dfy_setup: {
        usd: "$39",
        cny: "¥199",
      },
      msp_license: {
        usd: "$499–$2,999/yr",
        cny: "¥3,600–¥21,600/yr",
      },
    },
  },
};

/**
 * Helper builders derived from SITE_CONFIG so all GitHub Release,
 * Discussion, and media links stay 100% in sync with `githubRepo` & `releaseVersion`.
 */
export function getRepoUrls(cfg = SITE_CONFIG) {
  const base = `https://github.com/${cfg.githubRepo}`;
  const v = cfg.releaseVersion;
  const masterDl = `${base}/releases/download/${cfg.masterReleaseTag}`;
  const nodeDl = `${base}/releases/download/${cfg.nodeReleaseTag}`;

  return {
    repo: base,
    releases: `${base}/releases`,
    masterReleasePage: `${base}/releases/tag/${cfg.masterReleaseTag}`,
    nodeReleasePage: `${base}/releases/tag/${cfg.nodeReleaseTag}`,
    discussions: `${base}/discussions`,
    issues: `${base}/issues`,
    securityDoc: `${base}/blob/main/SECURITY.md`,
    userManual: `${base}/blob/main/docs/USER_MANUAL.md`,
    aiSkillDoc: `${base}/blob/main/skills/relaymesh-operator/README.md`,
    mitLicense: `${base}/blob/main/LICENSE`,
    discord: cfg.discordUrl || `${base}/discussions`,
    wechatGuide: cfg.wechatGuideUrl || `${base}/discussions`,
    videos: {
      dramaA: `${base}/blob/main/docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_A%E7%89%88_%E5%8D%B3%E6%A2%A6%E5%AE%9E%E6%8B%8D%E8%9E%8D%E5%90%88Motion.mp4`,
      dramaB: `${base}/blob/main/docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_B%E7%89%88_%E7%BA%AF%E4%BB%A3%E7%A0%81%E9%AA%A8%E9%AA%BC%E8%A7%92%E8%89%B2%E5%8A%A8%E7%94%BB.mp4`,
      promoV2: `${base}/blob/main/docs/RelayMesh_v2.0.0_%E4%BA%A7%E5%93%81%E5%AE%A3%E4%BC%A0%E7%89%87.mp4`,
      dramaMotion: `${base}/blob/main/docs/RelayMesh_%E5%85%A8%E5%8A%9F%E8%83%BD%E8%B6%A3%E5%91%B3%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87.mp4`,
    },
    // Exact official release assets produced by release-master.yml & release-node.yml
    assets: {
      windows: {
        master: `${masterDl}/RelayMesh-Master-Desktop-${v}-windows-amd64.zip`,
        masterArm: `${masterDl}/RelayMesh-Master-Desktop-${v}-windows-arm64.zip`,
        node: `${nodeDl}/RelayMesh-Node-Desktop-Bundle-${v}-windows-amd64.zip`,
        filename: `RelayMesh-Master-Desktop-${v}-windows-amd64.zip`,
      },
      macos: {
        master: `${masterDl}/RelayMesh-Master-Desktop-${v}-darwin-universal.zip`,
        node: `${nodeDl}/RelayMesh-Node-Desktop-Bundle-${v}-darwin-universal.zip`,
        filename: `RelayMesh-Master-Desktop-${v}-darwin-universal.zip`,
      },
      linux: {
        master: `${masterDl}/RelayMesh-Master-Desktop-${v}-linux-amd64.tar.gz`,
        node: `${nodeDl}/RelayMesh-Node-Desktop-Bundle-${v}-linux-amd64.tar.gz`,
        service: `${nodeDl}/RelayMesh-Node-Service-${v}-linux-amd64.tar.gz`,
        filename: `RelayMesh-Master-Desktop-${v}-linux-amd64.tar.gz`,
      },
      android: {
        master: `${masterDl}/RelayMesh-Master-Mobile-${v}-android-universal.apk`,
        node: `${nodeDl}/RelayMesh-Node-Mobile-${v}-android-universal.apk`,
        filename: `RelayMesh-Master-Mobile-${v}-android-universal.apk`,
      },
      ios: {
        master: `${masterDl}/RelayMesh-Master-Mobile-${v}-ios-arm64.ipa`,
        node: `${nodeDl}/RelayMesh-Node-Mobile-${v}-ios-arm64.ipa`,
        filename: `RelayMesh-Master-Mobile-${v}-ios-arm64.ipa`,
      },
      relay: {
        linuxAmd64: `${masterDl}/relaymesh-relay-server-${v}-linux-amd64.tar.gz`,
        linuxArm64: `${masterDl}/relaymesh-relay-server-${v}-linux-arm64.tar.gz`,
        filename: `relaymesh-relay-server-${v}-linux-amd64.tar.gz`,
      },
    },
  };
}

/**
 * Resolves the live checkout URL for a given plan & region, or null if not yet wired.
 */
export function resolveCheckoutUrl(planId, region = "global", cfg = SITE_CONFIG) {
  const bucket = region === "cn" ? "cn" : "global";
  const planUrl = cfg.planCheckoutUrls?.[bucket]?.[planId];
  if (planUrl && planUrl.trim()) return planUrl.trim();
  const fallback = bucket === "cn" ? cfg.cnCheckoutUrl : cfg.globalCheckoutUrl;
  if (fallback && fallback.trim()) return fallback.trim();
  return null;
}
