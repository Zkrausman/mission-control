(function (root, factory) {
  "use strict";
  const api = factory();
  if (typeof module === "object" && module.exports) module.exports = api;
  if (root) root.MissionControlProjection = api;
})(typeof globalThis !== "undefined" ? globalThis : this, function () {
  "use strict";

  const own = (value, key) => Object.prototype.hasOwnProperty.call(value, key);
  const isRecord = value => value !== null && typeof value === "object" &&
    !Array.isArray(value) && (Object.getPrototypeOf(value) === Object.prototype ||
      Object.getPrototypeOf(value) === null);

  function dateTime(value) {
    const match = /^(\d{4})-(\d{2})-(\d{2})T([01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/.exec(value);
    if (!match) return false;
    const year = Number(match[1]), month = Number(match[2]), day = Number(match[3]);
    const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
    const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
    return month >= 1 && month <= 12 && day >= 1 && day <= days[month - 1] &&
      Number.isFinite(Date.parse(value));
  }

  function validateProjection(input) {
    const errors = [];
    const add = message => { if (errors.length < 100) errors.push(message); };
    const string = options => (value, path) => {
      if (typeof value !== "string") { add(path + " must be a string"); return; }
      const length = Array.from(value).length;
      if (options.min !== undefined && length < options.min) add(path + " is too short");
      if (options.max !== undefined && length > options.max) add(path + " is too long");
      if (options.pattern && !options.pattern.test(value)) add(path + " has an invalid format");
      if (options.values && !options.values.includes(value)) add(path + " has an unsupported value");
      if (options.dateTime && !dateTime(value)) add(path + " must be a valid date-time");
      if (options.constant !== undefined && value !== options.constant) add(path + " has an unsupported version");
    };
    const number = options => (value, path) => {
      if (!Number.isInteger(value)) add(path + " must be an integer");
      else if (options.min !== undefined && value < options.min) add(path + " is below its minimum");
    };
    const array = (itemCheck, unique = false) => (value, path) => {
      if (!Array.isArray(value)) { add(path + " must be an array"); return; }
      const seen = new Set();
      value.forEach((item, index) => {
        itemCheck(item, path + "[" + index + "]");
        if (unique) {
          const key = typeof item === "string" ? item : JSON.stringify(item);
          if (seen.has(key)) add(path + " must not contain duplicates");
          seen.add(key);
        }
      });
    };
    const object = (fields, required) => (value, path) => {
      if (!isRecord(value)) { add(path + " must be an object"); return; }
      for (const key of Object.keys(value)) {
        if (!own(fields, key)) add(path + "." + key + " is not an allowed field");
      }
      for (const key of required) {
        if (!own(value, key)) add(path + "." + key + " is required");
      }
      for (const key of Object.keys(fields)) {
        if (own(value, key)) fields[key](value[key], path + "." + key);
      }
    };
    const enumString = values => string({ values });
    const id = string({ pattern: /^[A-Z][A-Z0-9-]{1,31}$/ });
    const role = string({ pattern: /^[a-z][a-z0-9_-]{1,31}$/ });
    const gate = object({
      id: string({ pattern: /^[a-z][a-z0-9_-]{1,31}$/ }),
      status: enumString(["pending", "held", "blocked", "not_ready", "approved", "declined", "rejected", "unknown"])
    }, ["id", "status"]);
    const outcome = object({
      observed: string({ min: 1, max: 160 }),
      desired: string({ min: 1, max: 160 }),
      evidence_state: enumString(["fresh", "stale", "unavailable", "unknown"])
    }, ["observed", "desired", "evidence_state"]);
    const assignment = (value, path) => {
      object({
        state: enumString(["assigned", "unassigned", "unknown"]),
        role
      }, ["state"])(value, path);
      if (isRecord(value) && value.state === "assigned" && !own(value, "role")) {
        add(path + ".role is required when assignment is assigned");
      }
    };
    const workStart = object({
      state: enumString(["started", "not_started", "unknown"])
    }, ["state"]);
    const workItem = object({
      id,
      summary: string({ min: 1 }),
      stage: enumString(["backlog", "ready", "planning", "implementation", "review", "verification", "complete", "blocked"]),
      status: enumString(["queued", "ready", "in_progress", "blocked", "complete"]),
      prerequisite_ids: array(id, true),
      approval_gate_states: array(gate),
      review_state: enumString(["not_required", "pending", "passed", "changes_requested"]),
      verification_state: enumString(["not_run", "partial", "passed", "failed", "not_applicable"]),
      outcome_check: outcome,
      assignment,
      work_start: workStart
    }, ["id", "summary", "stage", "status", "prerequisite_ids", "approval_gate_states", "review_state", "verification_state", "outcome_check", "assignment", "work_start"]);
    const project = object({
      project_key: string({ pattern: /^[a-z0-9][a-z0-9-]{1,62}$/ }),
      display_name: string({ min: 1 }),
      owner_role: role,
      current_stage: enumString(["backlog", "ready", "planning", "implementation", "review", "verification", "complete", "blocked"]),
      status: enumString(["queued", "ready", "in_progress", "blocked", "complete"]),
      reconciliation: object({
        timezone: string({ min: 1 }),
        times: array(string({ pattern: /^([01]\d|2[0-3]):[0-5]\d$/ }), true)
      }, ["timezone", "times"]),
      resource_summary: object({
        max_parallel_work: number({ min: 1 }),
        paid_spend_state: enumString(["not_authorized", "separate_human_approval_required"])
      }, ["max_parallel_work", "paid_spend_state"]),
      work_items: array(workItem)
    }, ["project_key", "display_name", "owner_role", "current_stage", "status", "reconciliation", "resource_summary", "work_items"]);
    const rootCheck = object({
      projection_version: string({ constant: "1.0" }),
      as_of: string({ dateTime: true }),
      projects: array(project)
    }, ["projection_version", "as_of", "projects"]);

    rootCheck(input, "$");
    return { valid: errors.length === 0, errors };
  }

  const titleCase = value => {
    const words = value.split(/[_-]+/).filter(Boolean).map(part => part.toLowerCase());
    return words.length ? words[0].charAt(0).toUpperCase() + words[0].slice(1) +
      (words.length > 1 ? " " + words.slice(1).join(" ") : "") : "";
  };
  const stageLabel = value => titleCase(value);
  const statusLabel = {
    queued: "Queued · reported",
    ready: "Ready · reported",
    in_progress: "In progress · reported",
    blocked: "Blocked · reported",
    complete: "Complete · reported"
  };
  const freshnessDetail = {
    fresh: "Freshness is supplied by the projection; item timestamp and source provenance are not included.",
    stale: "Stale state is supplied; the observed outcome does not establish current completion.",
    unavailable: "The source is reported unavailable; no current result is inferred.",
    unknown: "No evidence record is reported; this remains unknown."
  };
  const gateLabel = {
    pending: "Pending · human decision",
    held: "Held · human pause",
    blocked: "Blocked · unmet prerequisite",
    not_ready: "Not ready · prerequisite",
    approved: "Approved · reported",
    declined: "Declined · reported",
    rejected: "Rejected · reported",
    unknown: "Unknown · no outcome supplied"
  };

  function adaptProject(project, projectionAsOf) {
    const stages = project.work_items.map(item => {
      const gates = item.approval_gate_states.map(entry => ({
        id: entry.id,
        label: titleCase(entry.id),
        status: entry.status
      }));
      const assignmentRole = item.assignment.role ||
        (item.assignment.state === "unassigned" ? "Unassigned" : "Unknown");
      return {
        id: item.id,
        name: item.summary,
        role: assignmentRole,
        stage: item.stage,
        state: item.status,
        prerequisites: item.prerequisite_ids.slice(),
        artifacts: null,
        evidence: {
          freshness: item.outcome_check.evidence_state,
          label: "Reported outcome check",
          source: "Source provenance · not supplied",
          age: "Item timestamp not supplied",
          observed: item.outcome_check.observed,
          desired: item.outcome_check.desired
        },
        gates,
        reviewState: item.review_state,
        verificationState: item.verification_state,
        assignment: { ...item.assignment },
        work_start: { ...item.work_start }
      };
    });
    const cases = project.work_items.map(item => ({
      id: item.id,
      title: item.summary,
      observed: item.outcome_check.observed,
      desired: item.outcome_check.desired,
      evidence_state: item.outcome_check.evidence_state,
      evidence_detail: freshnessDetail[item.outcome_check.evidence_state],
      gates: item.approval_gate_states.map(entry => ({
        id: entry.id,
        label: titleCase(entry.id),
        status: entry.status
      })),
      assignment: { ...item.assignment },
      work_start: { ...item.work_start },
      review_state: item.review_state,
      verification_state: item.verification_state,
      interpretation: item.assignment.state === "assigned" && item.work_start.state !== "started"
        ? "Assignment is not proof of work started."
        : "Review, verification, evidence, and gate states remain separate reported fields."
    }));
    return {
      projectionAsOf,
      project: {
        key: project.project_key,
        name: project.display_name,
        ownerRole: project.owner_role,
        currentStage: project.current_stage,
        status: project.status,
        summary: "Owner role · " + project.owner_role + " · Current stage · " +
          stageLabel(project.current_stage) + " · Status · " + statusLabel[project.status],
        reconciliation: {
          timezone: project.reconciliation.timezone,
          times: project.reconciliation.times.slice()
        },
        resourceSummary: {
          maxParallelWork: project.resource_summary.max_parallel_work,
          paidSpendState: project.resource_summary.paid_spend_state
        }
      },
      stages,
      cases
    };
  }

  function adaptProjection(input) {
    const checked = validateProjection(input);
    if (!checked.valid) return { valid: false, errors: checked.errors };
    const views = input.projects.map(project => adaptProject(project, input.as_of));
    return {
      valid: true,
      errors: [],
      views,
      view: views.length === 1 ? views[0] : null
    };
  }

  return { validateProjection, adaptProjection, gateLabel, statusLabel };
});
