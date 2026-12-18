terraform {
  required_version = ">= 1.16"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 8.4"
    }
  }
}

# 認証は gcloud auth application-default login の資格情報（ADC）を使う
provider "google" {
  project = var.project_id
  region  = var.region
}
