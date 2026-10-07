variable "project_id" {
  description = "GCPのプロジェクトID"
  type        = string
}

variable "region" {
  description = "リソースを作るリージョン"
  type        = string
  default     = "asia-northeast1"
}

variable "image_tag" {
  description = "Cloud Runで動かすイメージのタグ"
  type        = string
  default     = "v1"
}
