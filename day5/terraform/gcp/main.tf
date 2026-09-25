# ① Artifact Registry（手動の gcloud artifacts repositories create）
resource "google_artifact_registry_repository" "qr_api" {
  repository_id = "qr-api"
  location      = var.region
  format        = "DOCKER"
}

# ② Cloud Runの実行用サービスアカウント（手動ではデフォルトの強い権限のものを使っていた）
# このアプリはGCPの他のサービスを呼ばないので、ロールは何も付けない
resource "google_service_account" "qr_api_run" {
  account_id   = "qr-api-run"
  display_name = "qr-api Cloud Run runtime"
}

locals {
  # 例: asia-northeast1-docker.pkg.dev/<project>/qr-api/qr-api:v1
  image = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.qr_api.repository_id}/qr-api:${var.image_tag}"
}

# ③ Cloud Runサービス（手動の gcloud run deploy）
resource "google_cloud_run_v2_service" "qr_api" {
  name     = "qr-api"
  location = var.region

  # 既定では誤削除防止が有効で terraform destroy できないため無効にする（学習用）
  deletion_protection = false

  template {
    service_account = google_service_account.qr_api_run.email

    scaling {
      max_instance_count = 1 # 手動の --max-instances 1
    }

    containers {
      image = local.image

      # 手動の時のデフォルト値を明示（コードに書いておくと設定が一目でわかる）
      ports {
        container_port = 8080
      }
      resources {
        limits = {
          cpu    = "1"
          memory = "512Mi"
        }
        startup_cpu_boost = true
        # リクエストを処理していない間はCPUを絞る＝リクエストベース課金（gcloud run deployの既定）
        # 書かないとTerraformではfalse（CPU常時割り当て＝インスタンスベース課金、メモリ512Mi以上必須）になる
        cpu_idle = true
      }
    }
  }
}

# ④ 未認証アクセスを許可（手動の --allow-unauthenticated）
resource "google_cloud_run_v2_service_iam_member" "public" {
  name     = google_cloud_run_v2_service.qr_api.name
  location = google_cloud_run_v2_service.qr_api.location
  role     = "roles/run.invoker"
  member   = "allUsers"
}
