# Security scanning

What is checked by machine, where, and what to do with a finding.

| Check | Where | Blocks |
|---|---|---|
| Vulnerable npm packages that ship (high and critical) | `security.yml`, job *npm packages* (`scripts/ci/npm-audit.mjs`) | the pull request |
| Vulnerable Go functions that our code calls (`govulncheck`) | `security.yml`, job *Go modules* | the pull request |
| Secrets in the code; unsafe Dockerfile and Terraform settings (Trivy) | `security.yml`, job *Secrets and settings* | the pull request |
| Vulnerable packages inside each image, where a fix exists (Trivy) | `ecs-deploy.yml`, before the image is pushed | the deploy |

`security.yml` also runs every Monday: most findings are published about code that has not changed.
To make it block a merge, add its three jobs to the required checks of `main` (owner, in GitHub).

## A finding

1. Update the package. For npm: `npm update <package> --package-lock-only` at the repo root, then the tests.
2. If there is no fix, or it needs a larger upgrade: find out whether a request from outside can reach it.
3. If it cannot, accept it **with a reason and an end date**: `scripts/ci/npm-audit-exceptions.json` for npm,
   `.trivyignore.yaml` (`expired_at`, `statement`) for Trivy. After that date the check fails again.
4. If it can: treat it as an incident of the affected service, not as a chore.

Scanners are pinned to a version. Change the version on purpose, after reading its release notes: a scanner
runs with access to the code and, in the deploy, to the images.

## What a scanner does not find

- **External penetration test.** Needed before the first LIVE payment, and after a change to sign-in, payments
  or payouts. Scope: the public API, checkout, dashboard and admin console, callbacks, and the separation of merchants.
  Owner action: choose the tester, and give them a staging environment with TEST data only.
- **Secrets already in git.** Removing a file from the repository does not remove it from its history:
  the secret must be replaced. Secrets belong in AWS Secrets Manager, and in `.env` on a developer's machine.
