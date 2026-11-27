terraform {
  required_version = ">= 1.6"
  required_providers {
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "2.35.1"
    }
  }
}

provider "kubernetes" {
  config_path = var.kubeconfig
}

resource "kubernetes_namespace_v1" "app" {
  metadata {
    name = "gradeops"
    labels = {
      "pod-security.kubernetes.io/enforce" = "restricted"
      "managed-by"                         = "terraform"
    }
  }
}

resource "kubernetes_namespace_v1" "monitoring" {
  metadata {
    name   = "monitoring"
    labels = { "managed-by" = "terraform" }
  }
}

resource "kubernetes_resource_quota_v1" "app" {
  metadata {
    name      = "gradeops-quota"
    namespace = kubernetes_namespace_v1.app.metadata[0].name
  }
  spec {
    hard = {
      pods              = var.max_pods
      "requests.cpu"    = "1"
      "requests.memory" = "512Mi"
      "limits.cpu"      = "3"
      "limits.memory"   = "1Gi"
    }
  }
}

resource "kubernetes_limit_range_v1" "app" {
  metadata {
    name      = "gradeops-limits"
    namespace = kubernetes_namespace_v1.app.metadata[0].name
  }
  spec {
    limit {
      type            = "Container"
      default         = { cpu = "250m", memory = "64Mi" }
      default_request = { cpu = "25m", memory = "16Mi" }
    }
  }
}
