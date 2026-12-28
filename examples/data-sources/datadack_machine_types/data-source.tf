data "datadack_machine_types" "all" {}

# Names of the types with at least 8 GB of memory, and their monthly price in rupees.
output "large" {
  value = { for t in data.datadack_machine_types.all.machine_types : t.name => t.monthly_price if t.memory_gb >= 8 }
}
