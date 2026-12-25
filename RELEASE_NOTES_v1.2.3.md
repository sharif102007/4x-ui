# 4x-ui v1.2.3

This release removes the Docker workflow, image build files and Compose configuration. Existing images and previous runs are unaffected.

Tag pushes start Go validation and seven native Linux builds in parallel. A single publish job waits for all builds and checks to pass, checks the asset list and publishes the matching tag. Manual runs produce test artifacts only. Pull requests run validation only in this workflow.

Each build downloads Xray and the rule files concurrently. Missing required files fail the job. Unavailable optional regional rules produce warnings. GitHub stores the compressed archives without a second compression pass.

The Go application, dependencies and runtime settings are unchanged from v1.2.2. The CLI recognizes both v1.2.2 and v1.2.3 for live TLS reload. Keep a database backup before upgrading.
