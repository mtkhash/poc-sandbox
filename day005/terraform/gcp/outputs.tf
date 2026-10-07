output "image" {
  description = "pushするイメージ名"
  value       = local.image
}

output "url" {
  description = "Cloud RunのURL"
  value       = google_cloud_run_v2_service.qr_api.uri
}
