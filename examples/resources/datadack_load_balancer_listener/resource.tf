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

resource "datadack_load_balancer" "web" {
  name      = "web"
  type      = "application"
  subnet_id = datadack_subnet.app.id
}

resource "datadack_target_group" "web" {
  name   = "web"
  vpc_id = datadack_vpc.main.id
  port   = 8080
}

resource "datadack_load_balancer_listener" "http" {
  load_balancer_id = datadack_load_balancer.web.id
  protocol         = "HTTP"
  port             = 80
  target_group_id  = datadack_target_group.web.id
}

resource "datadack_load_balancer_listener" "https" {
  load_balancer_id = datadack_load_balancer.web.id
  protocol         = "HTTPS"
  port             = 443
  target_group_id  = datadack_target_group.web.id
  certificate_id   = "0193b1c2-0000-7000-8000-000000000004" # from the console's certificate manager
}
