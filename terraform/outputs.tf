output "namespaces" {
  value = [
    kubernetes_namespace_v1.app.metadata[0].name,
    kubernetes_namespace_v1.monitoring.metadata[0].name,
  ]
}
