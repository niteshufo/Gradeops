variable "kubeconfig" {
  description = "Path to the kubeconfig of the target cluster"
  type        = string
  default     = "~/.kube/config"
}

variable "max_pods" {
  description = "Pod quota for the application namespace"
  type        = number
  default     = 12
}
