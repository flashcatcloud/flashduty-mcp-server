---
name: flashduty-status-page
description: Communicate an outage or maintenance on a Flashduty status page - find the page and its components, check what is already posted, open a status incident with affected components, post timeline updates, and resolve it with components back to operational. Use when the user asks to update the status page, tell customers about an outage, post or resolve a public incident, or announce maintenance.
---

# Flashduty status page communication

The tools below are in the default `core` toolset. Templates and history need the `oncall-status-pages` toolset.
Posting is public and can email subscribers: show the user the exact title, message, components and statuses, and post only after they confirm.

## 1. Page and components

`query_status_pages()` lists every page with `page_id`, `name` and `components` (`component_id`, `name`, `section_id`). Pass `page_ids="<id>"` to fetch specific pages.
Map what is broken to component IDs; the IDs are strings like `01KC3GAZ6ZJE40H55GM31RPWZE`.

## 2. What is already posted

`list_status_changes(page_id=<id>, type="incident")` (or `type="maintenance"`) returns open events only: incidents not yet `resolved`, maintenances not yet `completed`. If one already covers this outage, add an update to it instead of opening a new one.

## 3. Open a status incident

`create_status_incident(page_id=<id>, title="...", message="...", status="investigating", affected_components="<component_id>:partial_outage,<component_id>:degraded", notify_subscribers=true)`
- `status`: `investigating`, `identified`, `monitoring` or `resolved`; default `investigating`.
- Component statuses: `degraded`, `partial_outage`, `full_outage`. A bare component ID means `partial_outage`.
- `notify_subscribers` defaults to false; set it only when the user wants subscribers notified.
- The result carries the new event's `change_id`, needed for updates.

## 4. Updates and resolution

`create_change_timeline(page_id=<id>, change_id=<id>, message="...", status="identified", component_changes='[{"component_id":"<id>","status":"degraded"}]')`
- `status` moves the event: `identified` -> `monitoring` -> `resolved` (maintenances: `scheduled`, `ongoing`, `completed`).
- `component_changes` is a JSON array string; component statuses here also allow `operational`.
- To resolve: `status="resolved"` and every affected component back to `operational`.
- `at` backdates an update (`"10m"` means ten minutes ago); omitted means now.

## Message wording

Say what users see, which components, since when, and when the next update comes. Leave out internal hostnames, alert names and causes not yet confirmed.
Predefined wording per status, with English and Chinese variants, comes from `status-page_template-list(page_id=<id>, type="pre_defined")`.

## History (`oncall-status-pages`)

`status-page_change-list(page_id=<id>, type="incident", status="resolved", since="30d")` returns past events with every update and component change; `type` and `status` are required. `status-page_change-info(page_id=<id>, change_id=<id>)` returns one event.
