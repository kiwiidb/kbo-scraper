#!/usr/bin/env bash
set -euo pipefail

# Configuration — adjust these
PROJECT_ID="${GCP_PROJECT_ID:?Set GCP_PROJECT_ID}"
REGION="europe-west1"
JOB_NAME="kbo-scraper"
GHCR_OWNER="${GHCR_OWNER:?Set GHCR_OWNER (GitHub org or username)}"
IMAGE="ghcr.io/$GHCR_OWNER/kbo-scraper:latest"

SECRETS="SFTP_HOST=SFTP_HOST:latest,SFTP_USER=SFTP_USER:latest,SFTP_PASS=SFTP_PASS:latest,WEBHOOK_URL=WEBHOOK_URL:latest"
ENV_VARS="REMOTE_DIR=.,ENTERPRISE_TYPE=1"

# Step 1: Build and push to GitHub Container Registry
docker build -t "$IMAGE" .
docker push "$IMAGE"

# Step 2: Create or update Cloud Run Job
COMMON_ARGS=(
  --region="$REGION"
  --project="$PROJECT_ID"
  --image="$IMAGE"
  --set-secrets="$SECRETS"
  --set-env-vars="$ENV_VARS"
  --task-timeout=10m
  --max-retries=1
  --memory=512Mi
)

if gcloud run jobs describe "$JOB_NAME" --region="$REGION" --project="$PROJECT_ID" 2>/dev/null; then
  gcloud run jobs update "$JOB_NAME" "${COMMON_ARGS[@]}"
else
  gcloud run jobs create "$JOB_NAME" "${COMMON_ARGS[@]}"
fi

echo ""
echo "Done! To run manually:"
echo "  gcloud run jobs execute $JOB_NAME --region=$REGION --project=$PROJECT_ID"
echo ""
echo "To set up daily schedule (3am UTC):"
echo "  gcloud scheduler jobs create http kbo-scraper-daily \\"
echo "    --location=$REGION \\"
echo "    --schedule='0 3 * * *' \\"
echo "    --uri='https://$REGION-run.googleapis.com/apis/run.googleapis.com/v1/namespaces/$PROJECT_ID/jobs/$JOB_NAME:run' \\"
echo "    --http-method=POST \\"
echo "    --oauth-service-account-email=\$(gcloud iam service-accounts list --filter='displayName:Compute Engine default' --format='value(email)' --project=$PROJECT_ID) \\"
echo "    --project=$PROJECT_ID"
