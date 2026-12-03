# CloudFlare Prometheus exporter

[<img src="ll-logo.png">](https://lablabs.io/)

We help companies build, run, deploy and scale software and infrastructure by embracing the right technologies and principles. Check out our website at <https://lablabs.io/>

---

## Description

Prometheus exporter exposing Cloudflare Analytics dashboard data on a per-zone basis, as well as Worker metrics.
The exporter is also able to scrape Zone metrics by Colocations (<https://www.cloudflare.com/network/>).

## Grafana Dashboard

![Dashboard](https://i.ibb.co/HDsqDF1/cf-exporter.png)

Our public dashboard is available at <https://grafana.com/grafana/dashboards/13133>

## Authentication

Authentication towards the Cloudflare API can be done in two ways:

### API token

The preferred way of authenticating is with an API token, for which the scope can be configured at the Cloudflare
dashboard.

**Important**: Cloudflare supports two types of API tokens:
- **User-level tokens**: Can access all accounts the user has permissions for. These tokens auto-discover all accessible accounts.
- **Account-scoped tokens**: Scoped to a specific account. When using account-scoped tokens, you **must** set the `CF_ACCOUNTS` environment variable with your account ID(s).

Required authentication scopes:

- `Zone/Analytics:Read` is required for zone-level metrics
- `Account/Account Analytics:Read` is required for Worker metrics and account usage metrics
- `Account/Account Settings:Read` is required for Worker metrics (for listing accessible accounts, scraping all available
  Workers included in authentication scope)
- `Zone/Firewall Services:Read` is required to fetch zone rule name for `cloudflare_zone_firewall_events_count` metric
- `Account/Account Rulesets:Read` is required to fetch account rule name for `cloudflare_zone_firewall_events_count` metric
- `Account:Load Balancing: Monitors and Pools:Read` is required to fetch pools origin health status `cloudflare_pool_origin_health_status` metric
- `Cloudflare Tunnel Read` is required to fetch Cloudflare Tunnel (Cloudflare Zero Trust) metrics

**To authenticate with a user-level token**:
- Set `CF_API_TOKEN` (omit `CF_API_EMAIL` and `CF_API_KEY`)
- The exporter will auto-discover all accounts you have access to
- [Shortcut to create the API token](https://dash.cloudflare.com/profile/api-tokens?permissionGroupKeys=%5B%7B%22key%22%3A%22account_analytics%22%2C%22type%22%3A%22read%22%7D%2C%7B%22key%22%3A%22account_settings%22%2C%22type%22%3A%22read%22%7D%2C%7B%22key%22%3A%22analytics%22%2C%22type%22%3A%22read%22%7D%2C%7B%22key%22%3A%22firewall_services%22%2C%22type%22%3A%22read%22%7D%5D&name=Cloudflare+Exporter&accountId=*&zoneId=all)

**To authenticate with an account-scoped token**:
- Set `CF_API_TOKEN` with your account-scoped token
- Set `CF_ACCOUNTS` with your account ID (find it in the Cloudflare dashboard URL: `https://dash.cloudflare.com/<ACCOUNT_ID>/...`)
- Example: `CF_ACCOUNTS=abc123def456` or for multiple accounts: `CF_ACCOUNTS=abc123,def456`

### User email + API key

To authenticate with user email + API key, use the `Global API Key` from the Cloudflare dashboard.
Beware that this key authenticates with write access to every Cloudflare resource.

To authenticate this way, set both `CF_API_KEY` and `CF_API_EMAIL`.

## Configuration

The exporter can be configured using env variables or command flags.

| **KEY** | **description** |
|-|-|
| `CF_API_EMAIL` |  user email (see <https://support.cloudflare.com/hc/en-us/articles/200167836-Managing-API-Tokens-and-Keys>) |
| `CF_API_KEY` |  API key associated with email (`CF_API_EMAIL` is required if this is set)|
| `CF_API_TOKEN` |  API authentication token (recommended before API key + email. Version 0.0.5+. see <https://developers.cloudflare.com/analytics/graphql-api/getting-started/authentication/api-token-auth>) |
| `CF_ACCOUNTS` |  (Required for account-scoped tokens) Cloudflare account IDs to monitor, comma delimited list. When using account-scoped API tokens, this must be set. User-level tokens can omit this to auto-discover all accessible accounts. |
| `CF_ZONES` |  (Optional) cloudflare zones to export, comma delimited list of zone ids. If not set, all zones from account are exported |
| `CF_EXCLUDE_ZONES` |  (Optional) cloudflare zones to exclude, comma delimited list of zone ids. If not set, no zones from account are excluded |
| `CF_TIMEOUT` | Set cloudflare request timeout. Default 10 seconds |
| `FREE_TIER` | (Optional) scrape only metrics included in free plan. Accepts `true` or `false`, default `false`. |
| `LISTEN` |  listen on addr:port (default `:8080`), omit addr to listen on all interfaces |
| `METRICS_PATH` |  path for metrics, default `/metrics` |
| `SCRAPE_DELAY` | scrape delay in seconds, default `300` |
| `SCRAPE_INTERVAL` | scrape interval in seconds (will query cloudflare every SCRAPE_INTERVAL seconds), default `60` |
| `METRICS_DENYLIST` | (Optional) cloudflare-exporter metrics to not export, comma delimited list of cloudflare-exporter metrics. If not set, all metrics are exported. When every metric a Cloudflare query would populate is denied, that query is skipped entirely, so no API call is made and no permission for it is needed. The one exception is the main zone analytics query, which is always issued |
| `ENABLE_PPROF` | (Optional) enable pprof profiling endpoints at `/debug/pprof/`. Accepts `true` or `false`, default `false`. **Warning**: Only enable in development/debugging environments |
| `ENABLE_EDGE_ERRORS_BY_PATH` | (Optional) enable edge errors by path metric. Accepts `true` or `false`, default `false`. See [Edge Errors by Path Metric](#edge-errors-by-path-metric-opt-in) |
| `ENABLE_ACCOUNT_USAGE_METRICS` | (Optional) enable account-level current calendar month HTTP data transfer metrics. Accepts `true` or `false`, default `false`. See [Account HTTP Data Transfer Usage Metrics](#account-http-data-transfer-usage-metrics-opt-in) |
| `ACCOUNT_USAGE_REQUEST_SOURCE` | (Optional) Cloudflare `requestSource` value for account usage metrics, default `eyeball`. |
| `ZONE_<NAME>` |  `DEPRECATED since 0.0.5` (optional) Zone ID. Add zones you want to scrape by adding env vars in this format. You can find the zone ids in Cloudflare dashboards. |
| `LOG_LEVEL` | Set loglevel. Options are error, warn, info, debug. default `error` |

Corresponding flags:

```
  -cf_api_email="": cloudflare api email, works with api_key flag
  -cf_api_key="": cloudflare api key, works with api_email flag
  -cf_api_token="": cloudflare api token (version 0.0.5+, preferred)
  -cf_accounts="": cloudflare accounts to monitor, comma delimited list (required for account-scoped API tokens)
  -cf_zones="": cloudflare zones to export, comma delimited list
  -cf_exclude_zones="": cloudflare zones to exclude, comma delimited list
  -cf_timeout="10s": cloudflare request timeout, default 10 seconds
  -free_tier=false: scrape only metrics included in free plan, default false
  -listen=":8080": listen on addr:port ( default :8080), omit addr to listen on all interfaces
  -metrics_path="/metrics": path for metrics, default /metrics
  -scrape_delay=300: scrape delay in seconds, defaults to 300
  -scrape_interval=60: scrape interval in seconds, defaults to 60
  -metrics_denylist="": cloudflare-exporter metrics to not export, comma delimited list
  -enable_pprof=false: enable pprof profiling endpoints at /debug/pprof/
  -enable_edge_errors_by_path=false: enable edge errors by path metric (high cardinality, opt-in)
  -enable_account_usage_metrics=false: enable account-level current calendar month HTTP data transfer metrics
  -account_usage_request_source="eyeball": Cloudflare requestSource value for account usage metrics
  -log_level="error": log level(error,warn,info,debug)
```

Note: `ZONE_<name>` configuration is not supported as flag.

## List of available metrics

```
# HELP cloudflare_worker_cpu_time CPU time quantiles by script name
# HELP cloudflare_worker_duration Duration quantiles by script name (GB*s)
# HELP cloudflare_worker_errors_count Number of errors by script name
# HELP cloudflare_worker_requests_count Number of requests sent to worker by script name
# HELP cloudflare_zone_bandwidth_cached Cached bandwidth per zone in bytes
# HELP cloudflare_zone_bandwidth_content_type Bandwidth per zone per content type
# HELP cloudflare_zone_bandwidth_country Bandwidth per country per zone
# HELP cloudflare_zone_bandwidth_ssl_encrypted Encrypted bandwidth per zone in bytes
# HELP cloudflare_zone_bandwidth_total Total bandwidth per zone in bytes
# HELP cloudflare_zone_colocation_edge_response_bytes Edge response bytes per colocation
# HELP cloudflare_zone_colocation_visits Total visits per colocation
# HELP cloudflare_zone_colocation_requests_total Total requests per colocation
# HELP cloudflare_zone_pageviews_total Pageviews per zone
# HELP cloudflare_zone_requests_cached Number of cached requests for zone
# HELP cloudflare_zone_requests_content_type Number of request for zone per content type
# HELP cloudflare_zone_requests_country Number of request for zone per country
# HELP cloudflare_zone_requests_origin_status_country_host Count of not cached requests for zone per origin HTTP status per country per host
# HELP cloudflare_zone_requests_origin_status_country_host_p50_ms P50 latency of not cached requests for zone per origin HTTP status per country per host, in ms
# HELP cloudflare_zone_requests_origin_status_country_host_p95_ms P95 latency of not cached requests for zone per origin HTTP status per country per host, in ms
# HELP cloudflare_zone_requests_origin_status_country_host_p99_ms P99 latency of not cached requests for zone per origin HTTP status per country per host, in ms
# HELP cloudflare_zone_requests_ssl_encrypted Number of encrypted requests for zone
# HELP cloudflare_zone_requests_status Number of request for zone per HTTP status
# HELP cloudflare_zone_requests_status_country_host Count of requests for zone per edge HTTP status per country per host
# HELP cloudflare_zone_requests_browser_map_page_views_count Number of successful requests for HTML pages per zone
# HELP cloudflare_zone_requests_total Number of requests for zone
# HELP cloudflare_zone_edge_errors_by_path Number of edge errors (4xx and 5xx) by request path
# HELP cloudflare_account_http_data_transfer_month_to_date_bytes Account-level HTTP data transfer for the current calendar month to date in bytes
# HELP cloudflare_account_http_data_transfer_projected_month_bytes Projected account-level HTTP data transfer for the current calendar month in bytes
# HELP cloudflare_account_http_data_transfer_month_elapsed_seconds Elapsed seconds in the current calendar month used for account-level HTTP data transfer projection
# HELP cloudflare_account_http_data_transfer_month_total_seconds Total seconds in the current calendar month used for account-level HTTP data transfer projection
# HELP cloudflare_zone_threats_country Threats per zone per country
# HELP cloudflare_zone_threats_total Threats per zone
# HELP cloudflare_zone_uniques_total Uniques per zone
# HELP cloudflare_zone_pool_health_status Reports the health of a pool, 1 for healthy, 0 for unhealthy
# HELP cloudflare_zone_pool_requests_total Requests per pool
# HELP cloudflare_logpush_failed_jobs_account_count Number of failed logpush jobs on the account level
# HELP cloudflare_logpush_failed_jobs_zone_count Number of failed logpush jobs on the zone level
# HELP cloudflare_r2_operation_count Number of operations performed by R2
# HELP cloudflare_r2_storage_bytes Storage used by R2
# HELP cloudflare_r2_storage_total_bytes Total storage used by R2
# HELP cloudflare_r2_upload_bytes_per_second Five-minute average uploaded bytes per second
# HELP cloudflare_r2_download_bytes_per_second Five-minute average downloaded bytes per second
# HELP cloudflare_r2_error_ratio Fraction of recorded requests that failed in the five-minute window
# HELP cloudflare_r2_traffic_scrape_timestamp_seconds Unix timestamp of successful traffic collection, or zero after failure
```

### R2 Bandwidth and Error Metrics

The bandwidth and error metrics are gauges over a rolling five-minute window ending at the existing `SCRAPE_DELAY`. They are already rates or ratios; do not apply `rate()` to them. Upload/download metrics have `account` and `bucket` labels. Error ratios also have a `status_class` label: `all`, `4xx`, `5xx`, `429`, or `other`. Each ratio uses all recorded bucket requests as its denominator. `429` is a subset of `4xx`; `all` also includes operations reported as errors without a matching HTTP error status. Idle buckets returned by the daily storage query report zero throughput and zero error ratios.

[Cloudflare bandwidth analytics](https://developers.cloudflare.com/r2/platform/metrics-analytics/#bandwidth-dataset) excludes transfers smaller than 100 KiB. This threshold applies to transfer size, not object size. Error ratios only cover requests recorded by R2, not client-side connection failures.

Traffic fields are included in the existing R2 GraphQL request, using the existing client and credentials. Daily storage and operation filters remain unchanged; aliased operation fields use the five-minute traffic window. A failed R2 query removes that account's traffic measurements and sets `cloudflare_r2_traffic_scrape_timestamp_seconds` to zero; the existing daily gauges retain their previous values. The timestamp also allows queries to reject measurements if the collection loop stops progressing. For example, with the default 60-second scrape interval:

```promql
cloudflare_r2_upload_bytes_per_second
and on (account, instance, job)
(time() - cloudflare_r2_traffic_scrape_timestamp_seconds < 180)
```

Adjust the freshness threshold if `SCRAPE_INTERVAL` changes. Bucket labels retain the jurisdiction prefix supplied by the analytics API, for example `eu_example-bucket`.

### Edge Errors by Path Metric (Opt-in)

The `cloudflare_zone_edge_errors_by_path` metric tracks edge errors (4xx/5xx) by request path. This enables path-based filtering in alerts to exclude known-noisy endpoints while catching real issues.

**Disabled by default** due to high cardinality. Enable with `ENABLE_EDGE_ERRORS_BY_PATH=true`.

Paths are normalized to reduce cardinality (e.g., `/users/123` → `/users/:id`, UUIDs → `:uuid`).

### Account HTTP Data Transfer Usage Metrics (Opt-in)

The account-level HTTP data transfer usage metrics expose current UTC calendar month usage and projected month usage.

**Disabled by default** to avoid extra GraphQL API calls. Enable with:

```bash
ENABLE_ACCOUNT_USAGE_METRICS=true
ACCOUNT_USAGE_REQUEST_SOURCE=eyeball
```

The exporter queries Cloudflare GraphQL Analytics API for the current UTC calendar month range:

```text
month_start -> now
```

Projected month usage is calculated as:

```text
projected_month = month_to_date / elapsed_month_seconds * total_month_seconds
```

This can be used for monthly quota, budget, or committed usage alerts.

Example alert:

```promql
cloudflare_account_http_data_transfer_projected_month_bytes > 100 * 1024 * 1024 * 1024 * 1024
```

## Helm chart repository

To deploy the exporter into Kubernetes, we recommend using our manager Helm repository:

```
helm repo add cloudflare-exporter https://lablabs.github.io/cloudflare-exporter/
helm install cloudflare-exporter/cloudflare-exporter
```

## Docker

### Build

Images are available at [Github Container Registry](https://github.com/lablabs/cloudflare-exporter/pkgs/container/cloudflare_exporter)

To speed up multi-arch image builds and avoid burden of maintaining a Dockerfile, we are using [ko](https://ko.build/).

For more information on how to push the container image to your remote repository take a look at the [official docs](https://ko.build/get-started/).

To build localy use `KO_DOCKER_REPO=ko.local`

```shell
ko build .
```

### Run

Authenticating with email + API key:

```
docker run --rm -p 8080:8080 -e CF_API_KEY=${CF_API_KEY} -e CF_API_EMAIL=${CF_API_EMAIL} ghcr.io/lablabs/cloudflare_exporter
```

API token:

```
docker run --rm -p 8080:8080 -e CF_API_TOKEN=${CF_API_TOKEN} ghcr.io/lablabs/cloudflare_exporter
```

Configure zones and listening port:

```
docker run --rm -p 8080:8081 -e CF_API_TOKEN=${CF_API_TOKEN} -e CF_ZONES=zoneid1,zoneid2,zoneid3 -e LISTEN=:8081 ghcr.io/lablabs/cloudflare_exporter
```

Disable non-free metrics:

```
docker run --rm -p 8080:8080 -e CF_API_TOKEN=${CF_API_TOKEN} -e FREE_TIER=true ghcr.io/lablabs/cloudflare_exporter
```

Access help:

```
docker run --rm -p 8080:8080 -i ghcr.io/lablabs/cloudflare_exporter --help
```

## Development

### Building and Testing

This project uses a Makefile for common development tasks. Available targets:

- `make help` - Show all available targets
- `make fmt` - Format Go code using `go fmt` and `goimports`
- `make fmt-check` - Check if code is properly formatted (CI-friendly)
- `make lint` - Run golangci-lint to check code quality
- `make check` - Run all checks (formatting + linting)
- `make build` - Build the binary (runs checks first)
- `make test` - Run end-to-end tests
- `make clean` - Remove build artifacts

### Prerequisites

Make sure you have the following tools installed:

```bash
# Install goimports for import formatting
go install golang.org/x/tools/cmd/goimports@latest

# Install golangci-lint for linting
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
```

### Common Workflows

```bash
# Format code and build
make fmt && make build

# Run all code quality checks
make check

# Clean and rebuild
make clean build
```

## Contributing and reporting issues

Feel free to create an issue in this repository if you have questions, suggestions or feature requests.

### Validation, linters and pull-requests

We want to provide high quality code and modules. For this reason we are using
several [pre-commit hooks](.pre-commit-config.yaml) and
[GitHub Actions workflow](.github/workflows/golangci-lint.yml). A pull-request to the
master branch will trigger these validations and lints automatically. Please
check your code before you will create pull-requests. See
[pre-commit documentation](https://pre-commit.com/) and
[GitHub Actions documentation](https://docs.github.com/en/actions) for further
details.

## License

[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](https://opensource.org/licenses/Apache-2.0)

See [LICENSE](LICENSE) for full details.

    Licensed to the Apache Software Foundation (ASF) under one
    or more contributor license agreements.  See the NOTICE file
    distributed with this work for additional information
    regarding copyright ownership.  The ASF licenses this file
    to you under the Apache License, Version 2.0 (the
    "License"); you may not use this file except in compliance
    with the License.  You may obtain a copy of the License at

      https://www.apache.org/licenses/LICENSE-2.0

    Unless required by applicable law or agreed to in writing,
    software distributed under the License is distributed on an
    "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
    KIND, either express or implied.  See the License for the
    specific language governing permissions and limitations
    under the License.
