// The farm on Railway, as Railway's Infrastructure as Code. From this folder: `bun install`, then
// `railway config plan` to see the changes and `railway config apply` to make them. Secrets are
// `preserve()`: their values live on Railway, set with `railway variable set`, never in this file.
import { defineRailway, github, preserve, project, service, volume } from "railway/iac";

export default defineRailway(() => {
  // The SQLite file: cats, plays and sessions. Losing it loses the books, not the cats' wallets.
  const data = volume("farm-data", { region: "europe-west4-drams3a", sizeMB: 1024 });

  const farm = service("solucky-bots", {
    source: github("solucky-games/solucky-bots", { branch: "main" }),
    build: { builder: "DOCKERFILE", dockerfilePath: "Dockerfile" },
    healthcheck: "/healthz",
    healthcheckTimeout: 60,
    // Exactly one: two would play every cat twice, and a volume takes one replica anyway.
    replicas: { "europe-west4-drams3a": 1 },
    deploy: {
      // The cats play around the clock.
      sleepApplication: false,
      restartPolicyType: "ALWAYS",
      // Time to stop betting and note what is on its way. The next start picks it up either way.
      drainingSeconds: 10,
    },
    volumeMounts: { "/data": data },
    env: {
      DATA_DIR: "/data",
      // The image runs as a user that cannot write to a fresh volume.
      RAILWAY_RUN_UID: "0",
      // Every wallet of the farm comes from it. Keep a copy: without it, the cats' SOL is lost.
      FARM_SECRET: preserve(),
      // Turns what owners write into settings. Without it, settings are made by hand.
      ANTHROPIC_API_KEY: preserve(),
      // A devnet RPC of your own can go in RPC_URL: the public one takes 10
      // requests a second. The sign-in text names RAILWAY_PUBLIC_DOMAIN, or
      // PUBLIC_URL for a domain of your own.
    },
  });

  return project("solucky-bots", { resources: [farm, data] });
});
