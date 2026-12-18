# ⑦ ALB（受付）→ リスナー（80番の窓口）→ ターゲットグループ（転送先の名簿）
resource "aws_lb" "qr_api" {
  name               = "qr-api-alb"
  load_balancer_type = "application"
  subnets            = data.aws_subnets.default.ids
  security_groups    = [aws_security_group.alb.id]
}

resource "aws_lb_target_group" "qr_api" {
  name        = "qr-api-tg"
  protocol    = "HTTP"
  port        = 3000
  vpc_id      = data.aws_vpc.default.id
  target_type = "ip" # Fargateはタスクごとに専用のIPを持つ

  # 手動の時は既定の300秒で、削除のたびに5分待たされた
  deregistration_delay = 30

  health_check {
    path = "/"
  }
}

resource "aws_lb_listener" "http" {
  load_balancer_arn = aws_lb.qr_api.arn
  protocol          = "HTTP"
  port              = 80

  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.qr_api.arn
  }
}
