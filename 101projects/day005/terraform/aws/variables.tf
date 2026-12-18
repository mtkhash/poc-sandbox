variable "region" {
  description = "リソースを作るリージョン"
  type        = string
  default     = "ap-northeast-1"
}

variable "image_tag" {
  description = "Fargateで動かすイメージのタグ"
  type        = string
  default     = "v1"
}
