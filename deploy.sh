#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

service=keypooler
profile=kailas-peopop
region=ap-south-1
bucket=orkait-platform-artifacts-936706105879
test -z "$(git status --porcelain)" || { echo "commit first: the version is the commit" >&2; exit 1; }
version=$(git rev-parse --short=7 HEAD)
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT

CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$out/$service" ./cmd/$service
tar -czf "$out/$service-linux-arm64.tar.gz" -C "$out" "$service" -C "$PWD" migrations
aws s3 cp --only-show-errors --profile "$profile" --region "$region" "$out/$service-linux-arm64.tar.gz" "s3://$bucket/$service/$version/$service-linux-arm64.tar.gz"
aws ssm put-parameter --profile "$profile" --region "$region" --name "/orkait/prod/$service/VERSION" --type String --value "$version" --overwrite >/dev/null

instance=$(aws ec2 describe-instances --profile "$profile" --region "$region" \
  --filters Name=tag:Name,Values=platform-keypooler-prod Name=instance-state-name,Values=running \
  --query 'Reservations[0].Instances[0].InstanceId' --output text)
command=$(aws ssm send-command --profile "$profile" --region "$region" --instance-ids "$instance" \
  --document-name AWS-RunShellScript --parameters "commands=/usr/local/bin/platform-update $service" \
  --query Command.CommandId --output text)
aws ssm wait command-executed --profile "$profile" --region "$region" --command-id "$command" --instance-id "$instance"
echo "deployed $service $version to $instance"
