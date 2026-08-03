export const LANGUAGES = [
  { code: "es", label: "español" },
  { code: "en", label: "English" },
  { code: "fr", label: "français" },
  { code: "pt", label: "português" },
  { code: "de", label: "Deutsch" },
];

import { STR } from "./strings.js";

export const STAGES = [
  { id: "ingest", label: STR.stages.ingest },
  { id: "diagnose", label: STR.stages.diagnose },
  { id: "parse_local", label: STR.stages.parse_local },
  { id: "build_payload", label: STR.stages.build_payload },
  { id: "extract", label: STR.stages.extract },
  { id: "generate_vault", label: STR.stages.generate_vault },
];

export const REVIEW_MODES = [
  { id: "validate", label: "Validar" },
  { id: "translate", label: "Spec" },
  { id: "document", label: "Code" },
  { id: "edge_cases", label: "Edge cases" },
];

// LIBRARY_MODES covers the same four review modes plus "extract" (the
// ingestion pipeline's hand-off prompt) — the five templates the Library
// page's Phase D "Prompts" tab shows.
export const LIBRARY_MODES = [
  { id: "extract", label: "Extracción" },
  { id: "validate", label: "Validar" },
  { id: "translate", label: "Spec" },
  { id: "document", label: "Code" },
  { id: "edge_cases", label: "Edge cases" },
];

// MoSCoW priority badges (Phase E). Empty priority renders no badge.
export const PRIORITY = {
  must: { label: "Must", variant: "bad" },
  should: { label: "Should", variant: "warn" },
  could: { label: "Could", variant: "info" },
  wont: { label: "Won't", variant: "dim" },
};

export const STORY_STATUS = {
  draft: { label: "Borrador", variant: "dim" },
  validated: { label: "Validada", variant: "ok" },
  spec: { label: "Spec", variant: "info" },
};

export const PIPELINE_STAGES = [
  { id: "draft", label: "Borrador", color: "var(--text-3)" },
  { id: "validated", label: "Validada", color: "var(--info)" },
  { id: "spec", label: "Spec lista", color: "var(--accent)" },
];
