import type { NextConfig } from "next";

// File names in public/fonts hold a content hash (src/app/fonts.css).
const FONT_CACHE = {
  source: "/fonts/:file*",
  headers: [{ key: "Cache-Control", value: "public, max-age=31536000, immutable" }],
};

const nextConfig: NextConfig = {
  async headers() {
    return [FONT_CACHE];
  },
  reactStrictMode: true,
  output: "standalone",
  // Proxy backend requests so the browser never calls the APIs cross-origin.
  async rewrites() {
    const goApiUrl = process.env.NEXT_PUBLIC_API_GO_URL || "http://localhost:8080";
    const pythonApiUrl = process.env.NEXT_PUBLIC_API_PYTHON_URL || "http://localhost:8081";
    return [
      { source: "/api/go/:path*", destination: `${goApiUrl}/api/:path*` },
      { source: "/api/python/:path*", destination: `${pythonApiUrl}/api/:path*` },
    ];
  },
};

export default nextConfig;
