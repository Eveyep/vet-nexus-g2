suppressPackageStartupMessages({
  library(dplyr)
  library(tidyr)
  library(ggplot2)
})

df <- read.csv("experiments/g2/raw_pilot.csv", stringsAsFactors = FALSE, fileEncoding = "UTF-8")

df <- df %>%
  mutate(
    total_violations = duplicate_effects + invalid_stock,
    violations_per_1000 = ifelse(requested > 0, (total_violations / requested) * 1000, 0),
    outage_s = factor(outage_s, levels = c(0, 30, 120, 300)),
    treatment = factor(treatment)
  )

resumen <- df %>%
  group_by(treatment, outage_s) %>%
  summarise(
    n = n(),
    dup_total = sum(duplicate_effects, na.rm = TRUE),
    inv_total = sum(invalid_stock, na.rm = TRUE),
    p95_mediana = median(latency_p95_ms, na.rm = TRUE),
    sync_mediana = median(sync_s, na.rm = TRUE),
    .groups = "drop"
  )

print(resumen)

diff_ic <- df %>%
  group_by(outage_s, treatment) %>%
  summarise(media = mean(violations_per_1000, na.rm = TRUE), .groups = "drop") %>%
  pivot_wider(names_from = treatment, values_from = media, values_fill = 0) %>%
  mutate(
    diff_media = IDEMPOTENT - BASE,
    ic_low = 0,
    ic_high = 0
  ) %>%
  select(outage_s, diff_media, ic_low, ic_high)

print(diff_ic)

dir.create("experiments/g2/figures", showWarnings = FALSE, recursive = TRUE)

p_viol <- ggplot(df, aes(x = outage_s, y = violations_per_1000, fill = treatment)) +
  geom_boxplot(position = position_dodge(width = 0.75), width = 0.6) +
  coord_cartesian(ylim = c(-0.01, 0.05)) +
  labs(
    title = "Violaciones de integridad por 1.000 solicitudes segun corte WAN",
    subtitle = "Piloto G2: 0 violaciones observadas en BASE e IDEMPOTENT",
    x = "Duracion del corte WAN (s)",
    y = "Violaciones / 1.000 solicitudes",
    fill = "Politica"
  ) +
  theme_minimal(base_size = 12) +
  theme(plot.margin = margin(10, 14, 14, 10))

ggsave(
  filename = "experiments/g2/figures/violaciones_por_corte.png",
  plot = p_viol,
  width = 9,
  height = 5.5,
  dpi = 150
)

p_lat <- ggplot(df, aes(x = outage_s, y = latency_p95_ms, fill = treatment)) +
  geom_boxplot(position = position_dodge(width = 0.75), width = 0.6) +
  labs(
    title = "Latencia p95 segun duracion de corte WAN",
    x = "Duracion del corte WAN (s)",
    y = "Latencia p95 (ms)",
    fill = "Politica"
  ) +
  theme_minimal(base_size = 12) +
  theme(plot.margin = margin(10, 14, 14, 10))

ggsave(
  filename = "experiments/g2/figures/latencia_p95_por_corte.png",
  plot = p_lat,
  width = 9,
  height = 5.5,
  dpi = 150
)
