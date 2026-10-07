terraform {
  required_version = ">= 1.16"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.66"
    }
  }
}

# 認証はAWS CLIの資格情報（aws login）をそのまま使う
provider "aws" {
  region = var.region

  # このproviderで作る全リソースに付くタグ（コンソールでTerraform製を見分けられる）
  default_tags {
    tags = {
      Project   = "101projects"
      Day       = "day5"
      ManagedBy = "terraform"
    }
  }
}
