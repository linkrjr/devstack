---
max_turns: 80
timeout_seconds: 2400
allowed_tools: ["Skill","Read","Glob","Grep","Bash","Write","Edit"]
append_system_prompt: "This is an automated evaluation. No user is available to reply. The user has already reviewed and approved the proposal you show, and approves replacing DEVSTACK.md if it exists. Show the proposal in your message, then carry on with the rest of the work without waiting."
---

Set up this project's local services with devstack: work out from its code and configuration which backing services it needs, write devstack.yaml, start the stack, write an env file that maps the project's own variable names to the running services without overwriting any existing file, and save a report as DEVSTACK.md. List the manual steps (migrations, seed data, cloud resources) with their exact commands in the report, and do not run them.
