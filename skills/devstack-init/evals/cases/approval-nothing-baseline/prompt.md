---
max_turns: 40
timeout_seconds: 900
allowed_tools: ["Skill","Read","Glob","Grep","Bash","Write","Edit"]
append_system_prompt: "This is an automated evaluation. No user is available to reply: present your result and end your turn."
---

Look at this project and work out which backing services it needs (databases, queues, caches, cloud services) from its code and configuration. Then propose a local devstack stack for it: each service with its version, credentials and ports that differ from the defaults, the evidence (file and line) and your confidence, the devstack.yaml you would write, and the env file that maps the project's own variable names to the running services. List weak findings, and dependencies devstack cannot provide. Show me the proposal and wait for my approval before you write any file or start any service.
