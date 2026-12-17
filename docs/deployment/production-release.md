# Releasing to production

Production runs one commit of `main` at a time. Every image is tagged with that
commit's SHA; production image tags are immutable, so `latest` is never used.

| Workflow | Does |
|---|---|
| `Terraform Production` | Plans or applies the infrastructure. Needs `image_tag` (the release SHA) for any task definition it registers. |
| `Production Deploy` | Approval, then: build, scan and push each image for the SHA; run the database migrations once; roll each service. |

## Setup (once)

1. In GitHub, create the environment **production** with required reviewers.
   The release waits for one of them.
2. Create the IAM role for releases, trusted through GitHub OIDC for this
   repository's `main` branch. It needs ECR push, `ecs:RegisterTaskDefinition`,
   `ecs:RunTask`, `ecs:UpdateService`, `ecs:Describe*` and `iam:PassRole` on
   the ECS task and execution roles. Store its ARN as the repository secret
   `AWS_PROD_DEPLOY_ROLE_ARN`.
3. First release, in this order:
   1. `Terraform Production`, action `apply`, `image_tag` = the release SHA.
      Services are created but cannot start yet: their images do not exist.
   2. `Production Deploy`, `ref` = the same SHA, services `all`. It pushes the
      images, creates the tables and starts every service.

## Each release

Run `Production Deploy` with the commit SHA from `main`.

- An image already pushed for that SHA is reused, so a re-run is cheap.
- Migrations run before any service rolls. If they fail, nothing is rolled.
  Their log is in CloudWatch: `/ecs/payment-gateway-production/migrator`.
- A service whose new tasks keep failing is rolled back by ECS to its last good
  revision, and that service's job fails.
- To roll back a release, run `Production Deploy` with the previous SHA.
  Migrations only add, so the older code still runs on the newer tables.

## Changing settings

Terraform registers a new task definition when service settings or secrets
change, but it does not roll the services (the deploy owns which revision runs).
After such an apply, run `Production Deploy` for the current SHA to roll them.
