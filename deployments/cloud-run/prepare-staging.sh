#!/usr/bin/env bash
# Reviewed foundation only. No runtime secret, invocation grant, service/job,
# scheduler, billing control or public audience is created by this script.
set -euo pipefail
if [[ "${1:-}" != "--apply-foundation" || "$#" != 1 ]]; then
  printf '%s\n' 'Review docs/STAGING_CLOUD_REVIEW_V0.6.md before running --apply-foundation.'
  exit 2
fi
readonly NUSA_PROJECT='nusa-staging-hedaedike'
readonly NUSA_NUMBER='299028666737'
readonly NUSA_REGION='europe-west1'
readonly NUSA_SOURCE_BUCKET='nusa-staging-hedaedike-source'
readonly NUSA_BUILD_SA="nusa-build@${NUSA_PROJECT}.iam.gserviceaccount.com"
test "$(gcloud projects describe "$NUSA_PROJECT" --format='value(projectNumber)')" = "$NUSA_NUMBER"

gcloud services enable run.googleapis.com cloudbuild.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com iam.googleapis.com iamcredentials.googleapis.com sts.googleapis.com --project="$NUSA_PROJECT" --quiet
for nusa_sa in nusa-build nusa-api nusa-worker; do
  gcloud iam service-accounts create "$nusa_sa" --project="$NUSA_PROJECT" --display-name="$nusa_sa staging NUSA" --quiet
done
gcloud artifacts repositories create nusa --project="$NUSA_PROJECT" --location="$NUSA_REGION" --repository-format=docker --description='Reviewed NUSA staging game images' --quiet
gcloud storage buckets create "gs://${NUSA_SOURCE_BUCKET}" --project="$NUSA_PROJECT" --location="$NUSA_REGION" --uniform-bucket-level-access --public-access-prevention --quiet
gcloud artifacts repositories add-iam-policy-binding nusa --project="$NUSA_PROJECT" --location="$NUSA_REGION" --member="serviceAccount:${NUSA_BUILD_SA}" --role=roles/artifactregistry.writer --quiet
gcloud storage buckets add-iam-policy-binding "gs://${NUSA_SOURCE_BUCKET}" --member="serviceAccount:${NUSA_BUILD_SA}" --role=roles/storage.objectViewer --quiet
gcloud projects add-iam-policy-binding "$NUSA_PROJECT" --member="serviceAccount:${NUSA_BUILD_SA}" --role=roles/logging.logWriter --condition=None --quiet
gcloud projects add-iam-policy-binding "$NUSA_PROJECT" --member="serviceAccount:${NUSA_BUILD_SA}" --role=roles/serviceusage.serviceUsageConsumer --condition=None --quiet
printf '%s\n' 'NUSA foundation created. No source upload, build, secret or runtime deployment has run.'
