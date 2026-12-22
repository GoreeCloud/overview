# Competitive objectives

Internal document revision: rev.1. Last edited: 2026-12-22T11:42:32Z.

Homepage, Homarr, Glance, Grafana and Portainer are design references. No comparison has been measured, so this page claims no advantage over them.

| Objective | How it is checked | Status |
| --- | --- | --- |
| Old data never looks current | Data goes stale even if collection stops | Tested |
| One broken source never breaks the page | Crash, hang and denial tests | Tested |
| "Unknown" never looks healthy | Unassessed items are not counted as healthy | Implemented. Wording checked by hand |
| Only declared data is kept | Undeclared values are refused | Tested |
| Nothing can be changed from the dashboard | No write operation exists in the API or connectors | Tested for the API and the GitHub source |
| Trace a change from commit to deployment | Recorded evidence for each step | Not started |
