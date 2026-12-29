resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_subnet" "app" {
  name              = "app-1"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.0.0/24"
  availability_zone = "ap-south-3a"
}

# Without a security group nobody reaches the load balancer.
resource "datadack_security_group" "public" {
  name   = "public"
  vpc_id = datadack_vpc.main.id
}

resource "datadack_security_group_rule" "http" {
  security_group_id = datadack_security_group.public.id
  direction         = "inbound"
  protocol          = "tcp"
  from_port         = 80
  to_port           = 80
  cidr              = "0.0.0.0/0"
}

resource "datadack_load_balancer" "web" {
  name               = "web"
  type               = "application"
  subnet_id          = datadack_subnet.app.id
  security_group_ids = [datadack_security_group.public.id]
}

resource "datadack_target_group" "web" {
  name              = "web"
  vpc_id            = datadack_vpc.main.id
  port              = 8080
  health_check_path = "/"
}

resource "datadack_load_balancer_listener" "http" {
  load_balancer_id = datadack_load_balancer.web.id
  protocol         = "HTTP"
  port             = 80
  target_group_id  = datadack_target_group.web.id
}

output "dns_name" {
  value = datadack_load_balancer.web.dns_name
}
