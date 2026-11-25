import packageJson from "../../package.json";

import { t } from "@/i18n";

const currentYear = new Date().getFullYear();

export const APP_CONFIG = {
  name: "Lumen",
  version: packageJson.version,
  copyright: `© ${currentYear}, Lumen · built on ARTEX (AGPL-3.0).`,
  meta: {
    title: "Lumen — Autonomous Penetration Testing Console",
    description: t("Console for the LLM-driven autonomous penetration testing system"),
  },
};
