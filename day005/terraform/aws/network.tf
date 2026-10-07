# 既存のデフォルトVPC・サブネットを「読むだけ」（data）。Terraformは作りも消しもしない
data "aws_vpc" "default" {
  default = true
}

data "aws_subnets" "default" {
  filter {
    name   = "vpc-id"
    values = [data.aws_vpc.default.id]
  }
  filter {
    name   = "default-for-az"
    values = ["true"]
  }
}

# ⑥ セキュリティグループ（手動の $ALB_SG / $TASK_SG の受け渡しは参照で書ける）
resource "aws_security_group" "alb" {
  name        = "qr-api-alb-sg"
  description = "qr-api ALB"
  vpc_id      = data.aws_vpc.default.id
}

resource "aws_security_group" "task" {
  name        = "qr-api-task-sg"
  description = "qr-api Fargate task"
  vpc_id      = data.aws_vpc.default.id
}

# ALB: 80番をインターネットから
resource "aws_vpc_security_group_ingress_rule" "alb_http" {
  security_group_id = aws_security_group.alb.id
  ip_protocol       = "tcp"
  from_port         = 80
  to_port           = 80
  cidr_ipv4         = "0.0.0.0/0"
}

# タスク: 3000番をALBからだけ
resource "aws_vpc_security_group_ingress_rule" "task_from_alb" {
  security_group_id            = aws_security_group.task.id
  ip_protocol                  = "tcp"
  from_port                    = 3000
  to_port                      = 3000
  referenced_security_group_id = aws_security_group.alb.id
}

# 送信（アウトバウンド）の許可。手動（CLI/コンソール）では「全送信を許可」が自動で付くが、
# Terraformで作ったセキュリティグループには付かないので明示する
#  - ALB → タスクへの転送
#  - タスク → ECR（イメージのpull）・CloudWatch Logs
resource "aws_vpc_security_group_egress_rule" "alb_all" {
  security_group_id = aws_security_group.alb.id
  ip_protocol       = "-1"
  cidr_ipv4         = "0.0.0.0/0"
}

resource "aws_vpc_security_group_egress_rule" "task_all" {
  security_group_id = aws_security_group.task.id
  ip_protocol       = "-1"
  cidr_ipv4         = "0.0.0.0/0"
}
