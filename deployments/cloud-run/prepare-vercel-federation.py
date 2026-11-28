"""Print a narrow NUSA federation plan; mutate only with explicit --apply.

Run in the owner-authorized Cloud Shell after the separate frontend review.
Inputs are public Vercel project/team identifiers, never credentials.
"""
import argparse
import json
import re
import subprocess

PROJECT = "nusa-staging-hedaedike"
NUMBER = "299028666737"
REGION = "europe-west1"
POOL = "nusa-vercel"
PROVIDER = "nusa"
ACCOUNT = "nusa-vercel-invoker"
EMAIL = ACCOUNT + "@" + PROJECT + ".iam.gserviceaccount.com"
TEAM = "luksuri-reka"
VERCEL_PROJECT = "nusa-staging"
SUBJECT = "owner:" + TEAM + ":project:" + VERCEL_PROJECT + ":environment:production"


def plan(project_id, owner_id):
    if not re.fullmatch(r"prj_[A-Za-z0-9]+", project_id):
        raise ValueError("exact_vercel_project_id_required")
    if not re.fullmatch(r"team_[A-Za-z0-9]+", owner_id):
        raise ValueError("exact_vercel_team_id_required")
    condition = " && ".join([
        "assertion.owner == '" + TEAM + "'",
        "assertion.owner_id == '" + owner_id + "'",
        "assertion.project == '" + VERCEL_PROJECT + "'",
        "assertion.project_id == '" + project_id + "'",
        "assertion.environment == 'production'",
        "assertion.sub == '" + SUBJECT + "'",
    ])
    principal = ("principal://iam.googleapis.com/projects/" + NUMBER
                 + "/locations/global/workloadIdentityPools/" + POOL
                 + "/subject/" + SUBJECT)
    project = "--project=" + PROJECT
    commands = [
        ["iam", "service-accounts", "create", ACCOUNT, project,
         "--display-name=NUSA Vercel API invoker"],
        ["iam", "workload-identity-pools", "create", POOL, project,
         "--location=global", "--display-name=NUSA Vercel production"],
        ["iam", "workload-identity-pools", "providers", "create-oidc", PROVIDER,
         project, "--location=global", "--workload-identity-pool=" + POOL,
         "--issuer-uri=https://oidc.vercel.com/" + TEAM,
         "--allowed-audiences=https://vercel.com/" + TEAM,
         "--attribute-mapping=google.subject=assertion.sub,attribute.project_id=assertion.project_id,attribute.owner_id=assertion.owner_id,attribute.environment=assertion.environment",
         "--attribute-condition=" + condition],
        ["iam", "service-accounts", "add-iam-policy-binding", EMAIL, project,
         "--member=" + principal, "--role=roles/iam.workloadIdentityUser"],
        ["run", "services", "add-iam-policy-binding", "nusa-api-staging", project,
         "--region=" + REGION, "--member=serviceAccount:" + EMAIL,
         "--role=roles/run.invoker"],
    ]
    return commands


def run(args):
    return subprocess.run(["gcloud", *args, "--quiet"], text=True,
                          capture_output=True, check=False)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--vercel-project-id", required=True)
    parser.add_argument("--vercel-owner-id", required=True)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    commands = plan(args.vercel_project_id, args.vercel_owner_id)
    print(json.dumps({"apply": args.apply, "project": PROJECT,
                      "commands": [["gcloud", *c, "--quiet"] for c in commands]}, indent=2))
    if not args.apply:
        return
    metadata = run(["projects", "describe", PROJECT, "--format=json"])
    if metadata.returncode or str(json.loads(metadata.stdout).get("projectNumber")) != NUMBER:
        raise RuntimeError("unexpected_google_project")
    # Refuse existing/unknown resources instead of overwriting another trust.
    # A failed describe must be an explicit NOT_FOUND, not an auth/network error.
    for describe in [
        ["iam", "service-accounts", "describe", EMAIL, "--project=" + PROJECT],
        ["iam", "workload-identity-pools", "describe", POOL,
         "--project=" + PROJECT, "--location=global"],
    ]:
        result = run(describe)
        if result.returncode == 0:
            raise RuntimeError("resource_exists_review_before_resuming")
        if "NOT_FOUND" not in result.stderr:
            raise RuntimeError("preflight_failed_no_changes_applied")
    for command in commands:
        result = run(command)
        if result.returncode:
            raise RuntimeError("federation_step_failed_review_partial_state")
    print(json.dumps({"applied": True, "project": PROJECT,
                      "trusted_project_id": args.vercel_project_id,
                      "environment": "production", "invoker": EMAIL}))


if __name__ == "__main__":
    main()
