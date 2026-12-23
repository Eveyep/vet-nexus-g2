library(dplyr)
library(ggplot2)

df <- read.csv("experiments/g2/raw_pilot.csv", stringsAsFactors = FALSE)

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
    mean_viol_1k = mean(violations_per_1000),
    sd_viol_1k = sd(violations_per_1000),
    median_p95_ms = median(latency_p95_ms),
    .groups = "drop"
  )
print(resumen)

set.seed(2026)
wide_df <- df %>%
  select(seed, outage_s, treatment, violations_per_1000) %>%
  tidyr::pivot_wider(names_from = treatment, values_from = violations_per_1000)

if (all(c("BASE", "IDEMPOTENT") %in% names(wide_df))) {
  wide_df <- wide_df %>% mutate(diff_1k = IDEMPOTENT - BASE)

  ic_por_corte <- wide_df %>%
    group_by(outage_s) %>%
    summarise(
      diff_media = mean(diff_1k),
      ic_low = quantile(replicate(2000, mean(sample(diff_1k, replace = TRUE))), 0.025),
      ic_high = quantile(replicate(2000, mean(sample(diff_1k, replace = TRUE))), 0.975),
      .groups = "drop"
    )
  print(ic_por_corte)
}

dir.create("experiments/g2/figures", showWarnings = FALSE, recursive = TRUE)
p <- ggplot(df, aes(x = outage_s, y = violations_per_1000, fill = treatment)) +
  geom_boxplot(outlier.alpha = 0.6) +
  labs(
    title = "Violaciones de integridad por 1.000 solicitudes según corte WAN",
    x = "Duración del corte WAN (s)",
    y = "Violaciones / 1.000 solicitudes",
    fill = "Política"
  ) +
  theme_minimal()

ggsave("experiments/g2/figures/violaciones_por_corte.png", plot = p, width = 8, height = 5, dpi = 300)
