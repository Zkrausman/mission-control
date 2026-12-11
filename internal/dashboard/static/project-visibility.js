"use strict";

(function (root, factory) {
  const api = factory();
  if (typeof module === "object" && module.exports) module.exports = api;
  else root.MissionProjectVisibility = api;
})(typeof globalThis === "object" ? globalThis : this, function () {
  const staleAfterMs = 24 * 60 * 60 * 1000;
  const values = Object.freeze({ public: "Public", private: "Private", unknown: "Unknown" });
  const sources = Object.freeze({
    github_public_api: "GitHub public API",
    owner_supplied: "Owner-supplied metadata",
  });

  function describe(project, now = Date.now()) {
    const visibility = values[project?.visibility];
    const sourceLabel = sources[project?.visibility_source];
    const timestamp = project?.visibility_observed_at;
    const observed = Date.parse(timestamp);
    const hasMetadata = Boolean(visibility || sourceLabel || timestamp);
    const unknown = (source = hasMetadata ? "Visibility source or timestamp unavailable" : "No visibility observation supplied") => ({
      label: "Unknown",
      freshness: { label: "Unknown", className: "unknown" },
      sourceLabel: source,
      observedAt: "",
    });

    if (!visibility || !sourceLabel || !Number.isFinite(observed) || observed > now) return unknown();
    if (project.visibility_source === "github_public_api" && project.visibility !== "public") return unknown();
    if (project.visibility === "private" && project.visibility_source !== "owner_supplied") return unknown();

    const stale = now - observed > staleAfterMs;
    return {
      label: stale ? `Last observed ${visibility}` : `Observed ${visibility}`,
      freshness: { label: stale ? "Stale" : "Fresh", className: stale ? "stale" : "fresh" },
      sourceLabel,
      observedAt: timestamp,
    };
  }

  return Object.freeze({ describe });
});
