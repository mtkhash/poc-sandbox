# ① ECRリポジトリ
resource "aws_ecr_repository" "qr_api" {
  name         = "qr-api"
  force_delete = true # destroy時に中のイメージごと消す（手動の --force）
}

# ④ タスク実行ロール（ECSがECRからpullし、CloudWatch Logsに書くための権限）
resource "aws_iam_role" "task_execution" {
  name = "qr-api-task-execution"

  # 手動の ecs-tasks-trust-policy.json と同じ内容
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "ecs-tasks.amazonaws.com" }
      Action    = "sts:AssumeRole"
    }]
  })
}

resource "aws_iam_role_policy_attachment" "task_execution" {
  role       = aws_iam_role.task_execution.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

# ⑤ ロググループ
resource "aws_cloudwatch_log_group" "qr_api" {
  name              = "/ecs/qr-api"
  retention_in_days = 7
}

# ⑧ ECSクラスター
resource "aws_ecs_cluster" "qr_api" {
  name = "qr-api"
}

# ⑨ タスク定義（手動の task-definition.json と同じ内容。ACCOUNT_IDの置き換えも不要）
resource "aws_ecs_task_definition" "qr_api" {
  family                   = "qr-api"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.task_execution.arn

  runtime_platform {
    cpu_architecture        = "ARM64"
    operating_system_family = "LINUX"
  }

  container_definitions = jsonencode([{
    name         = "qr-api"
    image        = "${aws_ecr_repository.qr_api.repository_url}:${var.image_tag}"
    essential    = true
    portMappings = [{ containerPort = 3000, protocol = "tcp" }]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        awslogs-group         = aws_cloudwatch_log_group.qr_api.name
        awslogs-region        = var.region
        awslogs-stream-prefix = "qr-api"
      }
    }
  }])
}

# ⑩ ECSサービス（タスクを常に1台動かし、ターゲットグループに登録する見張り役）
resource "aws_ecs_service" "qr_api" {
  name            = "qr-api"
  cluster         = aws_ecs_cluster.qr_api.id
  task_definition = aws_ecs_task_definition.qr_api.arn
  desired_count   = 1
  launch_type     = "FARGATE"

  network_configuration {
    subnets          = data.aws_subnets.default.ids
    security_groups  = [aws_security_group.task.id]
    assign_public_ip = true # ECRからpullするため（NATもVPCエンドポイントも無い）
  }

  load_balancer {
    target_group_arn = aws_lb_target_group.qr_api.arn
    container_name   = "qr-api"
    container_port   = 3000
  }

  # ⑪ 手動の aws ecs wait services-stable にあたる。安定するまでapplyが終わらない
  wait_for_steady_state = true

  # ターゲットグループがALBに紐づく前にサービスを作るとエラーになるため、リスナーを先に作らせる
  # （サービスはリスナーを直接参照しないので、Terraformが自動では順番を判断できない）
  depends_on = [aws_lb_listener.http]
}
