output "registry" {
  description = "docker loginするレジストリ"
  value       = split("/", aws_ecr_repository.qr_api.repository_url)[0]
}

output "image" {
  description = "pushするイメージ名"
  value       = "${aws_ecr_repository.qr_api.repository_url}:${var.image_tag}"
}

output "url" {
  description = "ALBのURL"
  value       = "http://${aws_lb.qr_api.dns_name}"
}
