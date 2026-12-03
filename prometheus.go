package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/biter777/countries"
	cfaccounts "github.com/cloudflare/cloudflare-go/v4/accounts"
	cfzones "github.com/cloudflare/cloudflare-go/v4/zones"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/spf13/viper"
)

type MetricName string

func (mn MetricName) String() string {
	return string(mn)
}

const (
	zoneRequestTotalMetricName                      MetricName = "cloudflare_zone_requests_total"
	zoneRequestCachedMetricName                     MetricName = "cloudflare_zone_requests_cached"
	zoneRequestSSLEncryptedMetricName               MetricName = "cloudflare_zone_requests_ssl_encrypted"
	zoneRequestContentTypeMetricName                MetricName = "cloudflare_zone_requests_content_type"
	zoneRequestCountryMetricName                    MetricName = "cloudflare_zone_requests_country"
	zoneRequestHTTPStatusMetricName                 MetricName = "cloudflare_zone_requests_status"
	zoneRequestBrowserMapMetricName                 MetricName = "cloudflare_zone_requests_browser_map_page_views_count"
	zoneRequestOriginStatusCountryHostMetricName    MetricName = "cloudflare_zone_requests_origin_status_country_host"
	zoneRequestOriginStatusCountryHostP50MetricName MetricName = "cloudflare_zone_requests_origin_status_country_host_p50_ms"
	zoneRequestOriginStatusCountryHostP95MetricName MetricName = "cloudflare_zone_requests_origin_status_country_host_p95_ms"
	zoneRequestOriginStatusCountryHostP99MetricName MetricName = "cloudflare_zone_requests_origin_status_country_host_p99_ms"
	zoneRequestStatusCountryHostMetricName          MetricName = "cloudflare_zone_requests_status_country_host"
	zoneBandwidthTotalMetricName                    MetricName = "cloudflare_zone_bandwidth_total"
	zoneBandwidthCachedMetricName                   MetricName = "cloudflare_zone_bandwidth_cached"
	zoneBandwidthSSLEncryptedMetricName             MetricName = "cloudflare_zone_bandwidth_ssl_encrypted"
	zoneBandwidthContentTypeMetricName              MetricName = "cloudflare_zone_bandwidth_content_type"
	zoneBandwidthCountryMetricName                  MetricName = "cloudflare_zone_bandwidth_country"
	zoneThreatsTotalMetricName                      MetricName = "cloudflare_zone_threats_total"
	zoneThreatsCountryMetricName                    MetricName = "cloudflare_zone_threats_country"
	zoneThreatsTypeMetricName                       MetricName = "cloudflare_zone_threats_type"
	zonePageviewsTotalMetricName                    MetricName = "cloudflare_zone_pageviews_total"
	zoneUniquesTotalMetricName                      MetricName = "cloudflare_zone_uniques_total"
	zoneColocationVisitsMetricName                  MetricName = "cloudflare_zone_colocation_visits"
	zoneColocationEdgeResponseBytesMetricName       MetricName = "cloudflare_zone_colocation_edge_response_bytes"
	zoneColocationRequestsTotalMetricName           MetricName = "cloudflare_zone_colocation_requests_total"
	zoneFirewallEventsCountMetricName               MetricName = "cloudflare_zone_firewall_events_count"
	zoneHealthCheckEventsOriginCountMetricName      MetricName = "cloudflare_zone_health_check_events_origin_count"
	workerRequestsMetricName                        MetricName = "cloudflare_worker_requests_count"
	workerErrorsMetricName                          MetricName = "cloudflare_worker_errors_count"
	workerCPUTimeMetricName                         MetricName = "cloudflare_worker_cpu_time"
	workerDurationMetricName                        MetricName = "cloudflare_worker_duration"
	poolHealthStatusMetricName                      MetricName = "cloudflare_zone_pool_health_status"
	poolRequestsTotalMetricName                     MetricName = "cloudflare_zone_pool_requests_total"
	poolOriginHealthStatusMetricName                MetricName = "cloudflare_pool_origin_health_status"
	logpushFailedJobsAccountMetricName              MetricName = "cloudflare_logpush_failed_jobs_account_count"
	logpushFailedJobsZoneMetricName                 MetricName = "cloudflare_logpush_failed_jobs_zone_count"
	r2StorageTotalMetricName                        MetricName = "cloudflare_r2_storage_total_bytes"
	r2StorageMetricName                             MetricName = "cloudflare_r2_storage_bytes"
	r2OperationMetricName                           MetricName = "cloudflare_r2_operation_count"
	r2UploadMetricName                              MetricName = "cloudflare_r2_upload_bytes_per_second"
	r2DownloadMetricName                            MetricName = "cloudflare_r2_download_bytes_per_second"
	r2ErrorRatioMetricName                          MetricName = "cloudflare_r2_error_ratio"
	r2TrafficUpdatedMetricName                      MetricName = "cloudflare_r2_traffic_scrape_timestamp_seconds"
	tunnelInfoMetricName                            MetricName = "cloudflare_tunnel_info"
	tunnelHealthStatusMetricName                    MetricName = "cloudflare_tunnel_health_status"
	tunnelConnectorInfoMetricName                   MetricName = "cloudflare_tunnel_connector_info"
	tunnelConnectorActiveConnectionsMetricName      MetricName = "cloudflare_tunnel_connector_active_connections"
	zoneRequestASNMetricName                        MetricName = "cloudflare_zone_requests_asn"
	zoneBandwidthASNMetricName                      MetricName = "cloudflare_zone_bandwidth_asn"
	zoneEdgeErrorsByPathMetricName                  MetricName = "cloudflare_zone_edge_errors_by_path"
	accountHTTPDataTransferMonthToDateMetricName    MetricName = "cloudflare_account_http_data_transfer_month_to_date_bytes"
	accountHTTPDataTransferProjectedMonthMetricName MetricName = "cloudflare_account_http_data_transfer_projected_month_bytes"
	accountHTTPDataTransferMonthElapsedMetricName   MetricName = "cloudflare_account_http_data_transfer_month_elapsed_seconds"
	accountHTTPDataTransferMonthTotalMetricName     MetricName = "cloudflare_account_http_data_transfer_month_total_seconds"
)

type MetricsSet map[MetricName]struct{}

func (ms MetricsSet) Has(mn MetricName) bool {
	_, exists := ms[mn]
	return exists
}

func (ms MetricsSet) Add(mn MetricName) {
	ms[mn] = struct{}{}
}

// HasAll reports whether every named metric is in the set. Called on
// deniedMetrics to decide whether a fetch is worth doing at all.
func (ms MetricsSet) HasAll(mns ...MetricName) bool {
	for _, mn := range mns {
		if !ms.Has(mn) {
			return false
		}
	}
	return true
}

// deniedMetrics is the METRICS_DENYLIST set, written once at startup before the
// scrape loop starts and read-only afterwards.
var deniedMetrics = MetricsSet{}

var (
	// Requests
	zoneRequestTotal = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestTotalMetricName.String(),
		Help: "Number of requests for zone",
	}, []string{"zone", "account"},
	)

	zoneRequestCached = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestCachedMetricName.String(),
		Help: "Number of cached requests for zone",
	}, []string{"zone", "account"},
	)

	zoneRequestSSLEncrypted = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestSSLEncryptedMetricName.String(),
		Help: "Number of encrypted requests for zone",
	}, []string{"zone", "account"},
	)

	zoneRequestContentType = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestContentTypeMetricName.String(),
		Help: "Number of request for zone per content type",
	}, []string{"zone", "account", "content_type"},
	)

	zoneRequestCountry = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestCountryMetricName.String(),
		Help: "Number of request for zone per country",
	}, []string{"zone", "account", "country", "region"},
	)

	zoneRequestHTTPStatus = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestHTTPStatusMetricName.String(),
		Help: "Number of request for zone per HTTP status",
	}, []string{"zone", "account", "status"},
	)

	zoneRequestBrowserMap = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestBrowserMapMetricName.String(),
		Help: "Number of successful requests for HTML pages per zone",
	}, []string{"zone", "account", "family"},
	)

	zoneRequestOriginStatusCountryHost = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestOriginStatusCountryHostMetricName.String(),
		Help: "Count of not cached requests for zone per origin HTTP status per country per host",
	}, []string{"zone", "account", "status", "country", "host"},
	)

	zoneRequestOriginStatusCountryHostP50 = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestOriginStatusCountryHostP50MetricName.String(),
		Help: "P50 latency of not cached requests for zone per origin HTTP status per country per host, in ms",
	}, []string{"zone", "account", "status", "country", "host"},
	)

	zoneRequestOriginStatusCountryHostP95 = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestOriginStatusCountryHostP95MetricName.String(),
		Help: "P95 latency of not cached requests for zone per origin HTTP status per country per host, in ms",
	}, []string{"zone", "account", "status", "country", "host"},
	)

	zoneRequestOriginStatusCountryHostP99 = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestOriginStatusCountryHostP99MetricName.String(),
		Help: "P99 latency of not cached requests for zone per origin HTTP status per country per host, in ms",
	}, []string{"zone", "account", "status", "country", "host"},
	)

	zoneRequestStatusCountryHost = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneRequestStatusCountryHostMetricName.String(),
		Help: "Count of requests for zone per edge HTTP status per country per host",
	}, []string{"zone", "account", "status", "country", "host"},
	)

	zoneBandwidthTotal = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneBandwidthTotalMetricName.String(),
		Help: "Total bandwidth per zone in bytes",
	}, []string{"zone", "account"},
	)

	zoneBandwidthCached = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneBandwidthCachedMetricName.String(),
		Help: "Cached bandwidth per zone in bytes",
	}, []string{"zone", "account"},
	)

	zoneBandwidthSSLEncrypted = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneBandwidthSSLEncryptedMetricName.String(),
		Help: "Encrypted bandwidth per zone in bytes",
	}, []string{"zone", "account"},
	)

	zoneBandwidthContentType = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneBandwidthContentTypeMetricName.String(),
		Help: "Bandwidth per zone per content type",
	}, []string{"zone", "account", "content_type"},
	)

	zoneBandwidthCountry = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneBandwidthCountryMetricName.String(),
		Help: "Bandwidth per country per zone",
	}, []string{"zone", "account", "country", "region"},
	)

	zoneThreatsTotal = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneThreatsTotalMetricName.String(),
		Help: "Threats per zone",
	}, []string{"zone", "account"},
	)

	zoneThreatsCountry = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneThreatsCountryMetricName.String(),
		Help: "Threats per zone per country",
	}, []string{"zone", "account", "country", "region"},
	)

	zoneThreatsType = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneThreatsTypeMetricName.String(),
		Help: "Threats per zone per type",
	}, []string{"zone", "account", "type"},
	)

	zonePageviewsTotal = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zonePageviewsTotalMetricName.String(),
		Help: "Pageviews per zone",
	}, []string{"zone", "account"},
	)

	zoneUniquesTotal = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneUniquesTotalMetricName.String(),
		Help: "Uniques per zone",
	}, []string{"zone", "account"},
	)

	zoneColocationVisits = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneColocationVisitsMetricName.String(),
		Help: "Total visits per colocation",
	}, []string{"zone", "account", "colocation", "host"},
	)

	zoneColocationEdgeResponseBytes = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneColocationEdgeResponseBytesMetricName.String(),
		Help: "Edge response bytes per colocation",
	}, []string{"zone", "account", "colocation", "host"},
	)

	zoneColocationRequestsTotal = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneColocationRequestsTotalMetricName.String(),
		Help: "Total requests per colocation",
	}, []string{"zone", "account", "colocation", "host"},
	)

	zoneFirewallEventsCount = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneFirewallEventsCountMetricName.String(),
		Help: "Count of Firewall events",
	}, []string{"zone", "account", "action", "source", "rule", "host", "country"},
	)

	zoneHealthCheckEventsOriginCount = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: zoneHealthCheckEventsOriginCountMetricName.String(),
		Help: "Number of Heath check events per region per origin",
	}, []string{"zone", "account", "health_status", "origin_ip", "region", "fqdn"},
	)

	workerRequests = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: workerRequestsMetricName.String(),
		Help: "Number of requests sent to worker by script name",
	}, []string{"script_name", "account", "status"},
	)

	workerErrors = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: workerErrorsMetricName.String(),
		Help: "Number of errors by script name",
	}, []string{"script_name", "account", "status"},
	)

	workerCPUTime = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: workerCPUTimeMetricName.String(),
		Help: "CPU time quantiles by script name",
	}, []string{"script_name", "account", "status", "quantile"},
	)

	workerDuration = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: workerDurationMetricName.String(),
		Help: "Duration quantiles by script name (GB*s)",
	}, []string{"script_name", "account", "status", "quantile"},
	)

	poolHealthStatus = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: poolHealthStatusMetricName.String(),
		Help: "Reports the health of a pool, 1 for healthy, 0 for unhealthy.",
	},
		[]string{"zone", "account", "load_balancer_name", "pool_name"},
	)

	poolOriginHealthStatus = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: poolOriginHealthStatusMetricName.String(),
		Help: "Reports the origin health of a pool, 1 for healthy, 0 for unhealthy.",
	},
		[]string{"account", "pool_name", "origin_name", "ip"},
	)

	poolRequestsTotal = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: poolRequestsTotalMetricName.String(),
		Help: "Requests per pool",
	},
		[]string{"zone", "account", "load_balancer_name", "pool_name", "origin_name"},
	)

	logpushFailedJobsAccount = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: logpushFailedJobsAccountMetricName.String(),
		Help: "Number of failed logpush jobs on the account level",
	},
		[]string{"account", "destination", "job_id", "final"},
	)

	logpushFailedJobsZone = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: logpushFailedJobsZoneMetricName.String(),
		Help: "Number of failed logpush jobs on the zone level",
	},
		[]string{"destination", "job_id", "final"},
	)

	r2StorageTotal = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: r2StorageTotalMetricName.String(),
		Help: "Total storage used by R2",
	}, []string{"account"})

	r2Storage = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: r2StorageMetricName.String(),
		Help: "Storage used by R2",
	}, []string{"account", "bucket"})

	r2Operation = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: r2OperationMetricName.String(),
		Help: "Number of operations performed by R2",
	}, []string{"account", "bucket", "operation"})

	r2Upload = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: r2UploadMetricName.String(),
		Help: "Five-minute average uploaded bytes per second; excludes transfers smaller than 100 KiB",
	}, []string{"account", "bucket"})

	r2Download = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: r2DownloadMetricName.String(),
		Help: "Five-minute average downloaded bytes per second; excludes transfers smaller than 100 KiB",
	}, []string{"account", "bucket"})

	r2ErrorRatio = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: r2ErrorRatioMetricName.String(),
		Help: "Fraction of recorded requests that failed in the five-minute window; zero for idle buckets; 429 is included in 4xx",
	}, []string{"account", "bucket", "status_class"})

	r2TrafficUpdated = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: r2TrafficUpdatedMetricName.String(),
		Help: "Unix timestamp of the latest successful traffic collection; zero when the latest attempt failed",
	}, []string{"account"})

	tunnelInfo = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: tunnelInfoMetricName.String(),
		Help: "Reports Cloudflare Tunnel details",
	}, []string{"account", "tunnel_id", "tunnel_name", "tunnel_type"})

	tunnelHealthStatus = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: tunnelHealthStatusMetricName.String(),
		Help: "Reports the health of a Cloudflare Tunnel, 0 for unhealthy, 1 for healthy, 2 for degraded, 3 for inactive",
	}, []string{"account", "tunnel_id"})

	tunnelConnectorInfo = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: tunnelConnectorInfoMetricName.String(),
		Help: "Reports Cloudflare Tunnel connector details",
	}, []string{"account", "tunnel_id", "client_id", "version", "arch", "origin_ip"})

	tunnelConnectorActiveConnections = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: tunnelConnectorActiveConnectionsMetricName.String(),
		Help: "Reports number of active connections for a Cloudflare Tunnel connector",
	}, []string{"account", "tunnel_id", "client_id"})

	zoneRequestASN = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: zoneRequestASNMetricName.String(),
		Help: "Number of requests per ASN (Autonomous System Number)",
	}, []string{"zone", "account", "asn", "asn_description"})

	zoneBandwidthASN = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: zoneBandwidthASNMetricName.String(),
		Help: "Bandwidth per ASN (Autonomous System Number) in bytes",
	}, []string{"zone", "account", "asn", "asn_description"})

	zoneEdgeErrorsByPath = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: zoneEdgeErrorsByPathMetricName.String(),
		Help: "Number of edge errors (4xx and 5xx) by request path",
	}, []string{"zone", "account", "status", "host", "path"})

	accountHTTPDataTransferMonthToDate = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: accountHTTPDataTransferMonthToDateMetricName.String(),
		Help: "Account-level HTTP data transfer for the current calendar month to date in bytes",
	}, []string{"account"})

	accountHTTPDataTransferProjectedMonth = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: accountHTTPDataTransferProjectedMonthMetricName.String(),
		Help: "Projected account-level HTTP data transfer for the current calendar month in bytes",
	}, []string{"account"})

	accountHTTPDataTransferMonthElapsed = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: accountHTTPDataTransferMonthElapsedMetricName.String(),
		Help: "Elapsed seconds in the current calendar month used for account-level HTTP data transfer projection",
	}, []string{"account"})

	accountHTTPDataTransferMonthTotal = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: accountHTTPDataTransferMonthTotalMetricName.String(),
		Help: "Total seconds in the current calendar month used for account-level HTTP data transfer projection",
	}, []string{"account"})
)

func buildAllMetricsSet() MetricsSet {
	allMetricsSet := MetricsSet{}
	allMetricsSet.Add(zoneRequestTotalMetricName)
	allMetricsSet.Add(zoneRequestCachedMetricName)
	allMetricsSet.Add(zoneRequestSSLEncryptedMetricName)
	allMetricsSet.Add(zoneRequestContentTypeMetricName)
	allMetricsSet.Add(zoneRequestCountryMetricName)
	allMetricsSet.Add(zoneRequestHTTPStatusMetricName)
	allMetricsSet.Add(zoneRequestBrowserMapMetricName)
	allMetricsSet.Add(zoneRequestOriginStatusCountryHostMetricName)
	allMetricsSet.Add(zoneRequestOriginStatusCountryHostP50MetricName)
	allMetricsSet.Add(zoneRequestOriginStatusCountryHostP95MetricName)
	allMetricsSet.Add(zoneRequestOriginStatusCountryHostP99MetricName)
	allMetricsSet.Add(zoneRequestStatusCountryHostMetricName)
	allMetricsSet.Add(zoneBandwidthTotalMetricName)
	allMetricsSet.Add(zoneBandwidthCachedMetricName)
	allMetricsSet.Add(zoneBandwidthSSLEncryptedMetricName)
	allMetricsSet.Add(zoneBandwidthContentTypeMetricName)
	allMetricsSet.Add(zoneBandwidthCountryMetricName)
	allMetricsSet.Add(zoneThreatsTotalMetricName)
	allMetricsSet.Add(zoneThreatsCountryMetricName)
	allMetricsSet.Add(zoneThreatsTypeMetricName)
	allMetricsSet.Add(zonePageviewsTotalMetricName)
	allMetricsSet.Add(zoneUniquesTotalMetricName)
	allMetricsSet.Add(zoneColocationVisitsMetricName)
	allMetricsSet.Add(zoneColocationEdgeResponseBytesMetricName)
	allMetricsSet.Add(zoneColocationRequestsTotalMetricName)
	allMetricsSet.Add(zoneFirewallEventsCountMetricName)
	allMetricsSet.Add(zoneHealthCheckEventsOriginCountMetricName)
	allMetricsSet.Add(workerRequestsMetricName)
	allMetricsSet.Add(workerErrorsMetricName)
	allMetricsSet.Add(workerCPUTimeMetricName)
	allMetricsSet.Add(workerDurationMetricName)
	allMetricsSet.Add(poolHealthStatusMetricName)
	allMetricsSet.Add(poolOriginHealthStatusMetricName)
	allMetricsSet.Add(poolRequestsTotalMetricName)
	allMetricsSet.Add(logpushFailedJobsAccountMetricName)
	allMetricsSet.Add(logpushFailedJobsZoneMetricName)
	allMetricsSet.Add(r2StorageTotalMetricName)
	allMetricsSet.Add(r2StorageMetricName)
	allMetricsSet.Add(r2OperationMetricName)
	allMetricsSet.Add(r2UploadMetricName)
	allMetricsSet.Add(r2DownloadMetricName)
	allMetricsSet.Add(r2ErrorRatioMetricName)
	allMetricsSet.Add(r2TrafficUpdatedMetricName)
	allMetricsSet.Add(tunnelInfoMetricName)
	allMetricsSet.Add(tunnelHealthStatusMetricName)
	allMetricsSet.Add(tunnelConnectorInfoMetricName)
	allMetricsSet.Add(tunnelConnectorActiveConnectionsMetricName)
	allMetricsSet.Add(zoneRequestASNMetricName)
	allMetricsSet.Add(zoneBandwidthASNMetricName)
	allMetricsSet.Add(zoneEdgeErrorsByPathMetricName)
	allMetricsSet.Add(accountHTTPDataTransferMonthToDateMetricName)
	allMetricsSet.Add(accountHTTPDataTransferProjectedMonthMetricName)
	allMetricsSet.Add(accountHTTPDataTransferMonthElapsedMetricName)
	allMetricsSet.Add(accountHTTPDataTransferMonthTotalMetricName)
	return allMetricsSet
}

func buildFilteredMetricsSet(metricsDenylist []string) (MetricsSet, error) {
	deniedMetricsSet := MetricsSet{}
	allMetricsSet := buildAllMetricsSet()

	for _, metric := range metricsDenylist {
		if !allMetricsSet.Has(MetricName(metric)) {
			return nil, fmt.Errorf("metric %s doesn't exists", metric)
		}
		deniedMetricsSet.Add(MetricName(metric))
	}
	return deniedMetricsSet, nil
}

func mustRegisterMetrics() {
	if !deniedMetrics.Has(zoneRequestTotalMetricName) {
		prometheus.MustRegister(zoneRequestTotal)
	}
	if !deniedMetrics.Has(zoneRequestCachedMetricName) {
		prometheus.MustRegister(zoneRequestCached)
	}
	if !deniedMetrics.Has(zoneRequestSSLEncryptedMetricName) {
		prometheus.MustRegister(zoneRequestSSLEncrypted)
	}
	if !deniedMetrics.Has(zoneRequestContentTypeMetricName) {
		prometheus.MustRegister(zoneRequestContentType)
	}
	if !deniedMetrics.Has(zoneRequestCountryMetricName) {
		prometheus.MustRegister(zoneRequestCountry)
	}
	if !deniedMetrics.Has(zoneRequestHTTPStatusMetricName) {
		prometheus.MustRegister(zoneRequestHTTPStatus)
	}
	if !deniedMetrics.Has(zoneRequestBrowserMapMetricName) {
		prometheus.MustRegister(zoneRequestBrowserMap)
	}
	if !deniedMetrics.Has(zoneRequestOriginStatusCountryHostMetricName) {
		prometheus.MustRegister(zoneRequestOriginStatusCountryHost)
	}
	if !deniedMetrics.Has(zoneRequestOriginStatusCountryHostP50MetricName) {
		prometheus.MustRegister(zoneRequestOriginStatusCountryHostP50)
	}
	if !deniedMetrics.Has(zoneRequestOriginStatusCountryHostP95MetricName) {
		prometheus.MustRegister(zoneRequestOriginStatusCountryHostP95)
	}
	if !deniedMetrics.Has(zoneRequestOriginStatusCountryHostP99MetricName) {
		prometheus.MustRegister(zoneRequestOriginStatusCountryHostP99)
	}
	if !deniedMetrics.Has(zoneRequestStatusCountryHostMetricName) {
		prometheus.MustRegister(zoneRequestStatusCountryHost)
	}
	if !deniedMetrics.Has(zoneBandwidthTotalMetricName) {
		prometheus.MustRegister(zoneBandwidthTotal)
	}
	if !deniedMetrics.Has(zoneBandwidthCachedMetricName) {
		prometheus.MustRegister(zoneBandwidthCached)
	}
	if !deniedMetrics.Has(zoneBandwidthSSLEncryptedMetricName) {
		prometheus.MustRegister(zoneBandwidthSSLEncrypted)
	}
	if !deniedMetrics.Has(zoneBandwidthContentTypeMetricName) {
		prometheus.MustRegister(zoneBandwidthContentType)
	}
	if !deniedMetrics.Has(zoneBandwidthCountryMetricName) {
		prometheus.MustRegister(zoneBandwidthCountry)
	}
	if !deniedMetrics.Has(zoneThreatsTotalMetricName) {
		prometheus.MustRegister(zoneThreatsTotal)
	}
	if !deniedMetrics.Has(zoneThreatsCountryMetricName) {
		prometheus.MustRegister(zoneThreatsCountry)
	}
	if !deniedMetrics.Has(zoneThreatsTypeMetricName) {
		prometheus.MustRegister(zoneThreatsType)
	}
	if !deniedMetrics.Has(zonePageviewsTotalMetricName) {
		prometheus.MustRegister(zonePageviewsTotal)
	}
	if !deniedMetrics.Has(zoneUniquesTotalMetricName) {
		prometheus.MustRegister(zoneUniquesTotal)
	}
	if !deniedMetrics.Has(zoneColocationVisitsMetricName) {
		prometheus.MustRegister(zoneColocationVisits)
	}
	if !deniedMetrics.Has(zoneColocationEdgeResponseBytesMetricName) {
		prometheus.MustRegister(zoneColocationEdgeResponseBytes)
	}
	if !deniedMetrics.Has(zoneColocationRequestsTotalMetricName) {
		prometheus.MustRegister(zoneColocationRequestsTotal)
	}
	if !deniedMetrics.Has(zoneFirewallEventsCountMetricName) {
		prometheus.MustRegister(zoneFirewallEventsCount)
	}
	if !deniedMetrics.Has(zoneHealthCheckEventsOriginCountMetricName) {
		prometheus.MustRegister(zoneHealthCheckEventsOriginCount)
	}
	if !deniedMetrics.Has(workerRequestsMetricName) {
		prometheus.MustRegister(workerRequests)
	}
	if !deniedMetrics.Has(workerErrorsMetricName) {
		prometheus.MustRegister(workerErrors)
	}
	if !deniedMetrics.Has(workerCPUTimeMetricName) {
		prometheus.MustRegister(workerCPUTime)
	}
	if !deniedMetrics.Has(workerDurationMetricName) {
		prometheus.MustRegister(workerDuration)
	}
	if !deniedMetrics.Has(poolHealthStatusMetricName) {
		prometheus.MustRegister(poolHealthStatus)
	}
	if !deniedMetrics.Has(poolOriginHealthStatusMetricName) {
		prometheus.MustRegister(poolOriginHealthStatus)
	}
	if !deniedMetrics.Has(poolRequestsTotalMetricName) {
		prometheus.MustRegister(poolRequestsTotal)
	}
	if !deniedMetrics.Has(logpushFailedJobsAccountMetricName) {
		prometheus.MustRegister(logpushFailedJobsAccount)
	}
	if !deniedMetrics.Has(logpushFailedJobsZoneMetricName) {
		prometheus.MustRegister(logpushFailedJobsZone)
	}
	if !deniedMetrics.Has(r2StorageTotalMetricName) {
		prometheus.MustRegister(r2StorageTotal)
	}
	if !deniedMetrics.Has(r2StorageMetricName) {
		prometheus.MustRegister(r2Storage)
	}
	if !deniedMetrics.Has(r2OperationMetricName) {
		prometheus.MustRegister(r2Operation)
	}
	if !deniedMetrics.Has(r2UploadMetricName) {
		prometheus.MustRegister(r2Upload)
	}
	if !deniedMetrics.Has(r2DownloadMetricName) {
		prometheus.MustRegister(r2Download)
	}
	if !deniedMetrics.Has(r2ErrorRatioMetricName) {
		prometheus.MustRegister(r2ErrorRatio)
	}
	if !deniedMetrics.Has(r2TrafficUpdatedMetricName) {
		prometheus.MustRegister(r2TrafficUpdated)
	}
	if !deniedMetrics.Has(tunnelInfoMetricName) {
		prometheus.MustRegister(tunnelInfo)
	}
	if !deniedMetrics.Has(tunnelHealthStatusMetricName) {
		prometheus.MustRegister(tunnelHealthStatus)
	}
	if !deniedMetrics.Has(tunnelConnectorInfoMetricName) {
		prometheus.MustRegister(tunnelConnectorInfo)
	}
	if !deniedMetrics.Has(tunnelConnectorActiveConnectionsMetricName) {
		prometheus.MustRegister(tunnelConnectorActiveConnections)
	}
	if !deniedMetrics.Has(zoneRequestASNMetricName) {
		prometheus.MustRegister(zoneRequestASN)
	}
	if !deniedMetrics.Has(zoneBandwidthASNMetricName) {
		prometheus.MustRegister(zoneBandwidthASN)
	}
	if !deniedMetrics.Has(zoneEdgeErrorsByPathMetricName) {
		prometheus.MustRegister(zoneEdgeErrorsByPath)
	}
	if !deniedMetrics.Has(accountHTTPDataTransferMonthToDateMetricName) {
		prometheus.MustRegister(accountHTTPDataTransferMonthToDate)
	}
	if !deniedMetrics.Has(accountHTTPDataTransferProjectedMonthMetricName) {
		prometheus.MustRegister(accountHTTPDataTransferProjectedMonth)
	}
	if !deniedMetrics.Has(accountHTTPDataTransferMonthElapsedMetricName) {
		prometheus.MustRegister(accountHTTPDataTransferMonthElapsed)
	}
	if !deniedMetrics.Has(accountHTTPDataTransferMonthTotalMetricName) {
		prometheus.MustRegister(accountHTTPDataTransferMonthTotal)
	}
}

func fetchLoadblancerPoolsHealth(account cfaccounts.Account, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.Has(poolOriginHealthStatusMetricName) {
		return
	}

	pools := fetchLoadblancerPools(account)
	if pools == nil {
		return
	}

	for _, pool := range pools {
		if !pool.Enabled { // not enabled, no health values
			continue
		}
		if pool.Monitor == "" { // No monitor, no health values
			continue
		}
		for _, o := range pool.Origins {
			if !o.Enabled { // not enabled, no health values
				continue
			}
			healthy := 1 // Assume healthy
			if o.JSON.ExtraFields["healthy"].Raw() == "false" {
				healthy = 0 // Unhealthy
			}
			poolOriginHealthStatus.With(
				prometheus.Labels{
					"account":     account.Name,
					"pool_name":   pool.Name,
					"origin_name": o.Name,
					"ip":          o.Address,
				}).Set(float64(healthy))
		}
	}
}

func fetchWorkerAnalytics(account cfaccounts.Account, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.HasAll(workerRequestsMetricName, workerErrorsMetricName, workerCPUTimeMetricName, workerDurationMetricName) {
		return
	}

	r, err := fetchWorkerTotals(account.ID)
	if err != nil {
		log.Error("failed to fetch worker analytics for account ", account.ID, ": ", err)
		return
	}

	// Replace spaces with hyphens and convert to lowercase
	accountName := strings.ToLower(strings.ReplaceAll(account.Name, " ", "-"))

	for _, a := range r.Viewer.Accounts {
		for _, w := range a.WorkersInvocationsAdaptive {
			workerRequests.With(prometheus.Labels{"script_name": w.Dimensions.ScriptName, "account": accountName, "status": w.Dimensions.Status}).Set(float64(w.Sum.Requests))
			workerErrors.With(prometheus.Labels{"script_name": w.Dimensions.ScriptName, "account": accountName, "status": w.Dimensions.Status}).Set(float64(w.Sum.Errors))
			workerCPUTime.With(prometheus.Labels{"script_name": w.Dimensions.ScriptName, "account": accountName, "status": w.Dimensions.Status, "quantile": "P50"}).Set(float64(w.Quantiles.CPUTimeP50))
			workerCPUTime.With(prometheus.Labels{"script_name": w.Dimensions.ScriptName, "account": accountName, "status": w.Dimensions.Status, "quantile": "P75"}).Set(float64(w.Quantiles.CPUTimeP75))
			workerCPUTime.With(prometheus.Labels{"script_name": w.Dimensions.ScriptName, "account": accountName, "status": w.Dimensions.Status, "quantile": "P99"}).Set(float64(w.Quantiles.CPUTimeP99))
			workerCPUTime.With(prometheus.Labels{"script_name": w.Dimensions.ScriptName, "account": accountName, "status": w.Dimensions.Status, "quantile": "P999"}).Set(float64(w.Quantiles.CPUTimeP999))
			workerDuration.With(prometheus.Labels{"script_name": w.Dimensions.ScriptName, "account": accountName, "status": w.Dimensions.Status, "quantile": "P50"}).Set(float64(w.Quantiles.DurationP50))
			workerDuration.With(prometheus.Labels{"script_name": w.Dimensions.ScriptName, "account": accountName, "status": w.Dimensions.Status, "quantile": "P75"}).Set(float64(w.Quantiles.DurationP75))
			workerDuration.With(prometheus.Labels{"script_name": w.Dimensions.ScriptName, "account": accountName, "status": w.Dimensions.Status, "quantile": "P99"}).Set(float64(w.Quantiles.DurationP99))
			workerDuration.With(prometheus.Labels{"script_name": w.Dimensions.ScriptName, "account": accountName, "status": w.Dimensions.Status, "quantile": "P999"}).Set(float64(w.Quantiles.DurationP999))
		}
	}
}

func fetchLogpushAnalyticsForAccount(account cfaccounts.Account, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.Has(logpushFailedJobsAccountMetricName) {
		return
	}

	if viper.GetBool("free_tier") {
		return
	}

	r, err := fetchLogpushAccount(account.ID)

	if err != nil {
		log.Error("failed to fetch logpush analytics for account ", account.ID, ": ", err)
		return
	}

	for _, acc := range r.Viewer.Accounts {
		for _, LogpushHealthAdaptiveGroup := range acc.LogpushHealthAdaptiveGroups {
			logpushFailedJobsAccount.With(prometheus.Labels{"account": account.ID,
				"destination": LogpushHealthAdaptiveGroup.Dimensions.DestinationType,
				"job_id":      strconv.Itoa(LogpushHealthAdaptiveGroup.Dimensions.JobID),
				"final":       strconv.Itoa(LogpushHealthAdaptiveGroup.Dimensions.Final)}).Set(float64(LogpushHealthAdaptiveGroup.Count))
		}
	}
}

type r2BucketTraffic struct {
	upload   uint64
	download uint64
	requests uint64
	errors   map[string]uint64
}

func aggregateR2Traffic(account r2AccountResp) (map[string]*r2BucketTraffic, error) {
	if len(account.R2BandwidthGroups) >= gqlQueryLimit || len(account.R2TrafficOperations) >= gqlQueryLimit {
		return nil, fmt.Errorf("R2 traffic query reached group limit %d", gqlQueryLimit)
	}
	traffic := make(map[string]*r2BucketTraffic)
	getBucket := func(name string) *r2BucketTraffic {
		if traffic[name] == nil {
			traffic[name] = &r2BucketTraffic{errors: map[string]uint64{"all": 0, "4xx": 0, "5xx": 0, "429": 0, "other": 0}}
		}
		return traffic[name]
	}
	for _, row := range account.R2StorageGroups {
		getBucket(row.Dimensions.BucketName)
	}
	for _, row := range account.R2BandwidthGroups {
		bucket := getBucket(row.Dimensions.BucketName)
		bucket.upload += row.Sum.BytesUpload
		bucket.download += row.Sum.BytesDownload
	}
	for _, row := range account.R2TrafficOperations {
		status := row.Dimensions.ActionStatus
		if status != "success" && status != "userError" && status != "internalError" {
			return nil, fmt.Errorf("unknown R2 action status %q", status)
		}
		bucket := getBucket(row.Dimensions.BucketName)
		bucket.requests += row.Sum.Requests
		code := row.Dimensions.ResponseStatusCode
		if code >= 400 || status != "success" {
			bucket.errors["all"] += row.Sum.Requests
			category := "other"
			if code >= 400 && code < 500 {
				category = "4xx"
			}
			if code >= 500 && code < 600 {
				category = "5xx"
			}
			bucket.errors[category] += row.Sum.Requests
			if code == 429 {
				bucket.errors["429"] += row.Sum.Requests
			}
		}
	}
	return traffic, nil
}

func clearR2Traffic(account string) {
	labels := prometheus.Labels{"account": account}
	r2Upload.DeletePartialMatch(labels)
	r2Download.DeletePartialMatch(labels)
	r2ErrorRatio.DeletePartialMatch(labels)
	r2TrafficUpdated.With(prometheus.Labels{"account": account}).Set(0)
}

func fetchR2StorageForAccount(account cfaccounts.Account, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.HasAll(r2StorageTotalMetricName, r2StorageMetricName, r2OperationMetricName) {
		return
	}

	r, err := fetchR2Account(account.ID)

	if err != nil {
		clearR2Traffic(account.Name)
		return
	}
	for _, acc := range r.Viewer.Accounts {
		var totalStorage uint64
		for _, bucket := range acc.R2StorageGroups {
			totalStorage += bucket.Max.PayloadSize
			r2Storage.With(prometheus.Labels{"account": account.Name, "bucket": bucket.Dimensions.BucketName}).Set(float64(bucket.Max.PayloadSize))
		}
		for _, operation := range acc.R2StorageOperations {
			r2Operation.With(prometheus.Labels{"account": account.Name, "bucket": operation.Dimensions.BucketName, "operation": operation.Dimensions.Action}).Set(float64(operation.Sum.Requests))
		}
		r2StorageTotal.With(prometheus.Labels{"account": account.Name}).Set(float64(totalStorage))
		traffic, err := aggregateR2Traffic(acc)
		if err != nil {
			clearR2Traffic(account.Name)
			log.Errorf("invalid R2 traffic for account %s: %v", account.ID, err)
			continue
		}
		clearR2Traffic(account.Name)
		for bucketName, bucket := range traffic {
			r2Upload.With(prometheus.Labels{"account": account.Name, "bucket": bucketName}).Set(float64(bucket.upload) / r2TrafficWindow.Seconds())
			r2Download.With(prometheus.Labels{"account": account.Name, "bucket": bucketName}).Set(float64(bucket.download) / r2TrafficWindow.Seconds())
			for category, count := range bucket.errors {
				var ratio float64
				if bucket.requests > 0 {
					ratio = float64(count) / float64(bucket.requests)
				}
				r2ErrorRatio.With(prometheus.Labels{"account": account.Name, "bucket": bucketName, "status_class": category}).Set(ratio)
			}
		}
		r2TrafficUpdated.With(prometheus.Labels{"account": account.Name}).Set(float64(time.Now().Unix()))
	}
}

func fetchLogpushAnalyticsForZone(zones []cfzones.Zone, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.Has(logpushFailedJobsZoneMetricName) {
		return
	}

	if viper.GetBool("free_tier") {
		return
	}

	zoneIDs := extractZoneIDs(zones)
	if len(zoneIDs) == 0 {
		return
	}

	r, err := fetchLogpushZone(zoneIDs)

	if err != nil {
		log.Error("failed to fetch logpush analytics for zones: ", err)
		return
	}

	for _, zone := range r.Viewer.Zones {
		for _, LogpushHealthAdaptiveGroup := range zone.LogpushHealthAdaptiveGroups {
			logpushFailedJobsZone.With(prometheus.Labels{"destination": LogpushHealthAdaptiveGroup.Dimensions.DestinationType,
				"job_id": strconv.Itoa(LogpushHealthAdaptiveGroup.Dimensions.JobID),
				"final":  strconv.Itoa(LogpushHealthAdaptiveGroup.Dimensions.Final)}).Set(float64(LogpushHealthAdaptiveGroup.Count))
		}
	}
}

func fetchZoneColocationAnalytics(zones []cfzones.Zone, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.HasAll(zoneColocationVisitsMetricName, zoneColocationEdgeResponseBytesMetricName, zoneColocationRequestsTotalMetricName) {
		return
	}

	// Colocation metrics are not available in non-enterprise zones
	if viper.GetBool("free_tier") {
		return
	}

	zoneIDs := extractZoneIDs(zones)
	if len(zoneIDs) == 0 {
		return
	}

	r, err := fetchColoTotals(zoneIDs)
	if err != nil {
		log.Error("failed to fetch colocation analytics for zones: ", err)
		return
	}
	for _, z := range r.Viewer.Zones {
		name, account := findZoneAccountName(zones, z.ZoneTag)
		addColocationGroups(z.ColoGroups, name, account)
	}
}

type colocationKey struct {
	colo string
	host string
}

type colocationTotals struct {
	visits            uint64
	edgeResponseBytes uint64
	requests          uint64
}

// sumColocationGroups adds up the groups per colocation and host. The query
// groups by datetime as well, so one colocation and host spans many groups.
func sumColocationGroups(groups []coloGroup) map[colocationKey]colocationTotals {
	totals := make(map[colocationKey]colocationTotals)
	for _, g := range groups {
		k := colocationKey{colo: g.Dimensions.ColoCode, host: g.Dimensions.Host}
		t := totals[k]
		t.visits += g.Sum.Visits
		t.edgeResponseBytes += g.Sum.EdgeResponseBytes
		t.requests += g.Count
		totals[k] = t
	}
	return totals
}

func addColocationGroups(groups []coloGroup, name string, account string) {
	// Drop the previous fetch, so colocations without traffic don't keep their last value.
	label := prometheus.Labels{"zone": name, "account": account}
	zoneColocationVisits.DeletePartialMatch(label)
	zoneColocationEdgeResponseBytes.DeletePartialMatch(label)
	zoneColocationRequestsTotal.DeletePartialMatch(label)

	for k, t := range sumColocationGroups(groups) {
		labels := prometheus.Labels{"zone": name, "account": account, "colocation": k.colo, "host": k.host}
		zoneColocationVisits.With(labels).Set(float64(t.visits))
		zoneColocationEdgeResponseBytes.With(labels).Set(float64(t.edgeResponseBytes))
		zoneColocationRequestsTotal.With(labels).Set(float64(t.requests))
	}
}

func fetchZoneAnalytics(zones []cfzones.Zone, wg *sync.WaitGroup) {
	defer wg.Done()

	// No deniedMetrics guard: this query feeds ~30 metrics, so skipping it would
	// mean denylisting every single one of them.
	// None of the below referenced metrics are available in the free tier
	if viper.GetBool("free_tier") {
		return
	}

	zoneIDs := extractZoneIDs(zones)
	if len(zoneIDs) == 0 {
		return
	}

	r, err := fetchZoneTotals(zoneIDs)
	if err != nil {
		log.Error("failed to fetch zone analytics: ", err)
		return
	}

	for _, z := range r.Viewer.Zones {
		name, account := findZoneAccountName(zones, z.ZoneTag)
		z := z

		addHTTPGroups(&z, name, account)
		addFirewallGroups(&z, name, account)
		addHealthCheckGroups(&z, name, account)
		addHTTPAdaptiveGroups(&z, name, account)
	}
}

func addHTTPGroups(z *zoneResp, name string, account string) {
	// Nothing to do.
	if len(z.HTTP1mGroups) == 0 {
		return
	}

	// Clear stale series for this zone/account
	label := prometheus.Labels{"zone": name, "account": account}
	zoneRequestTotal.DeletePartialMatch(label)
	zoneRequestCached.DeletePartialMatch(label)
	zoneRequestSSLEncrypted.DeletePartialMatch(label)
	zoneRequestContentType.DeletePartialMatch(label)
	zoneBandwidthContentType.DeletePartialMatch(label)
	zoneRequestCountry.DeletePartialMatch(label)
	zoneBandwidthCountry.DeletePartialMatch(label)
	zoneThreatsCountry.DeletePartialMatch(label)
	zoneRequestHTTPStatus.DeletePartialMatch(label)
	zoneRequestBrowserMap.DeletePartialMatch(label)
	zoneBandwidthTotal.DeletePartialMatch(label)
	zoneBandwidthCached.DeletePartialMatch(label)
	zoneBandwidthSSLEncrypted.DeletePartialMatch(label)
	zoneThreatsTotal.DeletePartialMatch(label)
	zonePageviewsTotal.DeletePartialMatch(label)
	zoneUniquesTotal.DeletePartialMatch(label)

	zt := z.HTTP1mGroups[0]

	zoneRequestTotal.With(prometheus.Labels{"zone": name, "account": account}).Set(float64(zt.Sum.Requests))
	zoneRequestCached.With(prometheus.Labels{"zone": name, "account": account}).Set(float64(zt.Sum.CachedRequests))
	zoneRequestSSLEncrypted.With(prometheus.Labels{"zone": name, "account": account}).Set(float64(zt.Sum.EncryptedRequests))

	for _, ct := range zt.Sum.ContentType {
		zoneRequestContentType.With(prometheus.Labels{"zone": name, "account": account, "content_type": ct.EdgeResponseContentType}).Set(float64(ct.Requests))
		zoneBandwidthContentType.With(prometheus.Labels{"zone": name, "account": account, "content_type": ct.EdgeResponseContentType}).Set(float64(ct.Bytes))
	}

	for _, country := range zt.Sum.Country {
		c := countries.ByName(country.ClientCountryName)
		region := c.Info().Region.Info().Name

		zoneRequestCountry.With(prometheus.Labels{"zone": name, "account": account, "country": country.ClientCountryName, "region": region}).Set(float64(country.Requests))
		zoneBandwidthCountry.With(prometheus.Labels{"zone": name, "account": account, "country": country.ClientCountryName, "region": region}).Set(float64(country.Bytes))
		zoneThreatsCountry.With(prometheus.Labels{"zone": name, "account": account, "country": country.ClientCountryName, "region": region}).Set(float64(country.Threats))
	}

	for _, status := range zt.Sum.ResponseStatus {
		zoneRequestHTTPStatus.With(prometheus.Labels{"zone": name, "account": account, "status": strconv.Itoa(status.EdgeResponseStatus)}).Set(float64(status.Requests))
	}

	for _, browser := range zt.Sum.BrowserMap {
		zoneRequestBrowserMap.With(prometheus.Labels{"zone": name, "account": account, "family": browser.UaBrowserFamily}).Set(float64(browser.PageViews))
	}

	zoneBandwidthTotal.With(prometheus.Labels{"zone": name, "account": account}).Set(float64(zt.Sum.Bytes))
	zoneBandwidthCached.With(prometheus.Labels{"zone": name, "account": account}).Set(float64(zt.Sum.CachedBytes))
	zoneBandwidthSSLEncrypted.With(prometheus.Labels{"zone": name, "account": account}).Set(float64(zt.Sum.EncryptedBytes))

	zoneThreatsTotal.With(prometheus.Labels{"zone": name, "account": account}).Set(float64(zt.Sum.Threats))

	for _, t := range zt.Sum.ThreatPathing {
		zoneThreatsType.With(prometheus.Labels{"zone": name, "account": account, "type": t.Name}).Set(float64(t.Requests))
	}

	zonePageviewsTotal.With(prometheus.Labels{"zone": name, "account": account}).Set(float64(zt.Sum.PageViews))

	// Uniques
	zoneUniquesTotal.With(prometheus.Labels{"zone": name, "account": account}).Set(float64(zt.Unique.Uniques))
}

func addFirewallGroups(z *zoneResp, name string, account string) {
	// Nothing to do.
	if len(z.FirewallEventsAdaptiveGroups) == 0 {
		return
	}

	// Clear stale series for this zone/account
	label := prometheus.Labels{"zone": name, "account": account}
	zoneFirewallEventsCount.DeletePartialMatch(label)

	rulesMap := fetchFirewallRules(z.ZoneTag)
	for _, g := range z.FirewallEventsAdaptiveGroups {
		zoneFirewallEventsCount.With(
			prometheus.Labels{
				"zone":    name,
				"account": account,
				"action":  g.Dimensions.Action,
				"source":  g.Dimensions.Source,
				"rule":    normalizeRuleName(rulesMap[g.Dimensions.RuleID]),
				"host":    g.Dimensions.ClientRequestHTTPHost,
				"country": g.Dimensions.ClientCountryName,
			}).Set(float64(g.Count))
	}
}

func normalizeRuleName(initialText string) string {
	maxLength := 200
	nonSpaceName := strings.ReplaceAll(strings.ToLower(initialText), " ", "_")
	if len(nonSpaceName) > maxLength {
		return nonSpaceName[:maxLength]
	}
	return nonSpaceName
}

func addHealthCheckGroups(z *zoneResp, name string, account string) {
	if len(z.HealthCheckEventsAdaptiveGroups) == 0 {
		return
	}

	// Clear stale series for this zone/account
	label := prometheus.Labels{"zone": name, "account": account}
	zoneHealthCheckEventsOriginCount.DeletePartialMatch(label)

	for _, g := range z.HealthCheckEventsAdaptiveGroups {
		zoneHealthCheckEventsOriginCount.With(
			prometheus.Labels{
				"zone":          name,
				"account":       account,
				"health_status": g.Dimensions.HealthStatus,
				"origin_ip":     g.Dimensions.OriginIP,
				"region":        g.Dimensions.Region,
				"fqdn":          g.Dimensions.Fqdn,
			}).Set(float64(g.Count))
	}
}

func addHTTPAdaptiveGroups(z *zoneResp, name string, account string) {
	// Clear stale series for this zone/account
	label := prometheus.Labels{"zone": name, "account": account}
	zoneRequestOriginStatusCountryHost.DeletePartialMatch(label)
	zoneRequestOriginStatusCountryHostP50.DeletePartialMatch(label)
	zoneRequestOriginStatusCountryHostP95.DeletePartialMatch(label)
	zoneRequestOriginStatusCountryHostP99.DeletePartialMatch(label)
	zoneRequestStatusCountryHost.DeletePartialMatch(label)

	for _, g := range z.HTTPRequestsAdaptiveGroups {
		zoneRequestOriginStatusCountryHost.With(
			prometheus.Labels{
				"zone":    name,
				"account": account,
				"status":  strconv.Itoa(int(g.Dimensions.OriginResponseStatus)),
				"country": g.Dimensions.ClientCountryName,
				"host":    g.Dimensions.ClientRequestHTTPHost,
			}).Set(float64(g.Count))

		zoneRequestOriginStatusCountryHostP50.With(
			prometheus.Labels{
				"zone":    name,
				"account": account,
				"status":  strconv.Itoa(int(g.Dimensions.OriginResponseStatus)),
				"country": g.Dimensions.ClientCountryName,
				"host":    g.Dimensions.ClientRequestHTTPHost,
			}).Set(float64(g.Quantile.OriginResponseDurationMsP50))

		zoneRequestOriginStatusCountryHostP95.With(
			prometheus.Labels{
				"zone":    name,
				"account": account,
				"status":  strconv.Itoa(int(g.Dimensions.OriginResponseStatus)),
				"country": g.Dimensions.ClientCountryName,
				"host":    g.Dimensions.ClientRequestHTTPHost,
			}).Set(float64(g.Quantile.OriginResponseDurationMsP95))

		zoneRequestOriginStatusCountryHostP99.With(
			prometheus.Labels{
				"zone":    name,
				"account": account,
				"status":  strconv.Itoa(int(g.Dimensions.OriginResponseStatus)),
				"country": g.Dimensions.ClientCountryName,
				"host":    g.Dimensions.ClientRequestHTTPHost,
			}).Set(float64(g.Quantile.OriginResponseDurationMsP99))
	}

	for _, g := range z.HTTPRequestsEdgeCountryHost {
		zoneRequestStatusCountryHost.With(
			prometheus.Labels{
				"zone":    name,
				"account": account,
				"status":  strconv.Itoa(int(g.Dimensions.EdgeResponseStatus)),
				"country": g.Dimensions.ClientCountryName,
				"host":    g.Dimensions.ClientRequestHTTPHost,
			}).Set(float64(g.Count))
	}
}

func fetchEdgeErrorsByPathAnalytics(zones []cfzones.Zone, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.Has(zoneEdgeErrorsByPathMetricName) {
		return
	}

	if !viper.GetBool("enable_edge_errors_by_path") {
		return
	}

	if viper.GetBool("free_tier") {
		return
	}

	zoneIDs := extractZoneIDs(zones)
	if len(zoneIDs) == 0 {
		return
	}

	r, err := fetchEdgeErrorsByPath(zoneIDs)
	if err != nil {
		log.Error("failed to fetch edge errors by path: ", err)
		return
	}

	for _, z := range r.Viewer.Zones {
		name, account := findZoneAccountName(zones, z.ZoneTag)
		addEdgeErrorsByPath(&z, name, account)
	}
}

func addEdgeErrorsByPath(z *zoneRespEdgeErrorsByPath, name string, account string) {
	if len(z.HTTPRequestsAdaptiveGroups) == 0 {
		return
	}

	label := prometheus.Labels{"zone": name, "account": account}
	zoneEdgeErrorsByPath.DeletePartialMatch(label)

	for _, g := range z.HTTPRequestsAdaptiveGroups {
		zoneEdgeErrorsByPath.With(
			prometheus.Labels{
				"zone":    name,
				"account": account,
				"status":  strconv.Itoa(int(g.Dimensions.EdgeResponseStatus)),
				"host":    g.Dimensions.ClientRequestHTTPHost,
				"path":    normalizePath(g.Dimensions.ClientRequestPath),
			}).Add(float64(g.Count))
	}
}

func fetchLoadBalancerAnalytics(zones []cfzones.Zone, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.HasAll(poolHealthStatusMetricName, poolRequestsTotalMetricName) {
		return
	}

	// None of the below referenced metrics are available in the free tier
	if viper.GetBool("free_tier") {
		return
	}

	zoneIDs := extractZoneIDs(zones)
	if len(zoneIDs) == 0 {
		return
	}

	l, err := fetchLoadBalancerTotals(zoneIDs)
	if err != nil {
		log.Error("failed to fetch load balancer analytics: ", err)
		return
	}
	for _, lb := range l.Viewer.Zones {
		name, account := findZoneAccountName(zones, lb.ZoneTag)
		lb := lb
		addLoadBalancingRequestsAdaptive(&lb, name, account)
		addLoadBalancingRequestsAdaptiveGroups(&lb, name, account)
	}
}

func addLoadBalancingRequestsAdaptiveGroups(z *lbResp, name string, account string) {
	// Clear stale series for this zone/account
	label := prometheus.Labels{"zone": name, "account": account}
	poolRequestsTotal.DeletePartialMatch(label)

	for _, g := range z.LoadBalancingRequestsAdaptiveGroups {
		poolRequestsTotal.With(
			prometheus.Labels{
				"zone":               name,
				"account":            account,
				"load_balancer_name": g.Dimensions.LbName,
				"pool_name":          g.Dimensions.SelectedPoolName,
				"origin_name":        g.Dimensions.SelectedOriginName,
			}).Set(float64(g.Count))
	}
}

func addLoadBalancingRequestsAdaptive(z *lbResp, name string, account string) {
	// Clear stale series for this zone/account
	label := prometheus.Labels{"zone": name, "account": account}
	poolHealthStatus.DeletePartialMatch(label)

	for _, g := range z.LoadBalancingRequestsAdaptive {
		for _, p := range g.Pools {
			poolHealthStatus.With(
				prometheus.Labels{
					"zone":               name,
					"account":            account,
					"load_balancer_name": g.LbName,
					"pool_name":          p.PoolName,
				}).Set(float64(p.Healthy))
		}
	}
}

func fetchZeroTrustAnalyticsForAccount(account cfaccounts.Account, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.HasAll(tunnelInfoMetricName, tunnelHealthStatusMetricName, tunnelConnectorInfoMetricName, tunnelConnectorActiveConnectionsMetricName) {
		return
	}

	addCloudflareTunnelStatus(account)
}

func fetchAccountHTTPDataTransferAnalytics(account cfaccounts.Account, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.HasAll(accountHTTPDataTransferMonthToDateMetricName, accountHTTPDataTransferProjectedMonthMetricName, accountHTTPDataTransferMonthElapsedMetricName, accountHTTPDataTransferMonthTotalMetricName) {
		return
	}

	if !viper.GetBool("enable_account_usage_metrics") {
		return
	}

	now, monthStart, nextMonthStart := GetMonthRange()
	requestSource := viper.GetString("account_usage_request_source")

	r, err := fetchAccountHTTPDataTransfer(account.ID, monthStart, now, requestSource)
	if err != nil {
		log.Error("failed to fetch account HTTP data transfer analytics for account ", account.ID, ": ", err)
		return
	}

	elapsedSeconds := now.Sub(monthStart).Seconds()
	totalSeconds := nextMonthStart.Sub(monthStart).Seconds()

	addAccountHTTPDataTransfer(r, account, elapsedSeconds, totalSeconds)
}

func addAccountHTTPDataTransfer(r *cloudflareResponseAccountHTTPDataTransfer, account cfaccounts.Account, elapsedSeconds float64, totalSeconds float64) {
	accountName := account.Name
	if accountName == "" {
		accountName = account.ID
	} else {
		accountName = strings.ToLower(strings.ReplaceAll(accountName, " ", "-"))
	}

	labels := prometheus.Labels{"account": accountName}

	accountHTTPDataTransferMonthToDate.DeletePartialMatch(labels)
	accountHTTPDataTransferProjectedMonth.DeletePartialMatch(labels)
	accountHTTPDataTransferMonthElapsed.DeletePartialMatch(labels)
	accountHTTPDataTransferMonthTotal.DeletePartialMatch(labels)

	var monthToDateBytes uint64

	if len(r.Viewer.Accounts) > 0 && len(r.Viewer.Accounts[0].HTTPRequestsAdaptiveGroups) > 0 {
		monthToDateBytes = r.Viewer.Accounts[0].HTTPRequestsAdaptiveGroups[0].Sum.EdgeResponseBytes
	}

	projectedMonthBytes := 0.0
	if elapsedSeconds > 0 {
		projectedMonthBytes = float64(monthToDateBytes) / elapsedSeconds * totalSeconds
	}

	accountHTTPDataTransferMonthToDate.With(labels).Set(float64(monthToDateBytes))
	accountHTTPDataTransferProjectedMonth.With(labels).Set(projectedMonthBytes)
	accountHTTPDataTransferMonthElapsed.With(labels).Set(elapsedSeconds)
	accountHTTPDataTransferMonthTotal.With(labels).Set(totalSeconds)
}

func addCloudflareTunnelStatus(account cfaccounts.Account) {
	// Connectors are a separate API call per tunnel, so skip them entirely when
	// both connector metrics are denied.
	skipConnectors := deniedMetrics.HasAll(tunnelConnectorInfoMetricName, tunnelConnectorActiveConnectionsMetricName)

	tunnels := fetchCloudflareTunnels(account)
	for _, t := range tunnels {
		tunnelInfo.With(
			prometheus.Labels{
				"account":     account.Name,
				"tunnel_id":   t.ID,
				"tunnel_name": t.Name,
				"tunnel_type": string(t.TunType),
			}).Set(float64(1))

		tunnelHealthStatus.With(
			prometheus.Labels{
				"account":   account.Name,
				"tunnel_id": t.ID,
			}).Set(float64(getCloudflareTunnelStatusValue(string(t.Status))))

		// Each client/connector can open many connections to the Cloudflare edge,
		// we opt to not expose metrics for each individual connection. We do expose
		// an informational metric for each client/connector however.
		if skipConnectors {
			continue
		}

		clients := fetchCloudflareTunnelConnectors(account, t.ID)
		for _, c := range clients {
			originIP := ""
			if len(c.Conns) > 0 {
				originIP = c.Conns[0].OriginIP
			}

			tunnelConnectorInfo.With(
				prometheus.Labels{
					"account":   account.Name,
					"tunnel_id": t.ID,
					"client_id": c.ID,
					"version":   c.Version,
					"arch":      c.Arch,
					"origin_ip": originIP,
				}).Set(float64(1))

			tunnelConnectorActiveConnections.With(
				prometheus.Labels{
					"account":   account.Name,
					"tunnel_id": t.ID,
					"client_id": c.ID,
				}).Set(float64(len(c.Conns)))
		}
	}
}

// The status of the tunnel.
// Valid values are:
//   - inactive (tunnel has never been run)
//   - degraded (tunnel is active and able to serve traffic but in an unhealthy state)
//   - healthy (tunnel is active and able to serve traffic)
//   - down (tunnel can not serve traffic as it has no connections to the Cloudflare Edge).
func getCloudflareTunnelStatusValue(status string) uint8 {
	switch status {
	case "inactive":
		return 3
	case "degraded":
		return 2
	case "healthy":
		return 1
	case "down":
		return 0
	default:
		// Undefined status value returned by the API
		return 255
	}
}

func fetchZoneASNAnalytics(zones []cfzones.Zone, wg *sync.WaitGroup) {
	defer wg.Done()

	if deniedMetrics.HasAll(zoneRequestASNMetricName, zoneBandwidthASNMetricName) {
		return
	}

	// ASN metrics are not available in free tier
	if viper.GetBool("free_tier") {
		return
	}

	zoneIDs := extractZoneIDs(zones)
	if len(zoneIDs) == 0 {
		return
	}

	r, err := fetchASNTotals(zoneIDs)
	if err != nil {
		return
	}

	for _, z := range r.Viewer.Zones {
		name, account := findZoneAccountName(zones, z.ZoneTag)
		addASNGroups(&z, name, account)
	}
}

func addASNGroups(z *zoneRespASN, name string, account string) {
	if len(z.HTTPRequestsASNGroups) == 0 {
		return
	}

	for _, g := range z.HTTPRequestsASNGroups {
		asn := g.Dimensions.ClientASN
		asnDesc := g.Dimensions.ClientASNDescription
		if asnDesc == "" {
			asnDesc = "unknown"
		}

		zoneRequestASN.With(prometheus.Labels{
			"zone": name, "account": account, "asn": asn, "asn_description": asnDesc,
		}).Add(float64(g.Count))
		zoneBandwidthASN.With(prometheus.Labels{
			"zone": name, "account": account, "asn": asn, "asn_description": asnDesc,
		}).Add(float64(g.Sum.EdgeResponseBytes))
	}
}
