suppressPackageStartupMessages({
  library(dplyr)
  library(tidyr)
  library(ggplot2)
})

ruta <- "experiments/g2"
cortes <- c(0, 30, 120, 300)
semillas_previstas <- 12

df <- read.csv(file.path(ruta, "raw_pilot.csv"), stringsAsFactors = FALSE,
               fileEncoding = "UTF-8", na.strings = "NA")

stopifnot(
  !anyDuplicated(df$run_id),
  nrow(df) == semillas_previstas * length(cortes) * 2,
  all(df$requested > 0),
  !anyNA(df$duplicate_effects)
)

carga_por_par <- df %>%
  group_by(pair_id) %>%
  summarise(politicas = n_distinct(treatment), cargas = n_distinct(workload_sha256), .groups = "drop")
stopifnot(all(carga_por_par$politicas == 2), all(carga_por_par$cargas == 1))

df <- df %>% mutate(tasa_duplicados = 1000 * duplicate_effects / requested)

resumen <- df %>%
  group_by(outage_s, treatment) %>%
  summarise(
    n = n(),
    media = mean(tasa_duplicados),
    mediana = median(tasa_duplicados),
    desv_est = sd(tasa_duplicados),
    reintentos = sum(retries),
    duplicados = sum(duplicate_effects),
    unidades_de_mas = -sum(stock_diff_units),
    .groups = "drop"
  )

pares <- df %>%
  select(seed, outage_s, treatment, tasa_duplicados) %>%
  pivot_wider(names_from = treatment, values_from = tasa_duplicados) %>%
  mutate(D = IDEMPOTENT - BASE)

ic_bootstrap <- function(x, repeticiones = 10000) {
  medias <- replicate(repeticiones, mean(sample(x, replace = TRUE)))
  unname(quantile(medias, c(0.025, 0.975)))
}

p_permutacion <- function(x) {
  signos <- as.matrix(expand.grid(rep(list(c(-1, 1)), length(x))))
  medias <- as.vector(signos %*% x) / length(x)
  mean(abs(medias) >= abs(mean(x)) - 1e-12)
}

set.seed(2026)

principal <- pares %>%
  filter(outage_s > 0) %>%
  group_by(seed) %>%
  summarise(D = mean(D), .groups = "drop")

ic <- ic_bootstrap(principal$D)
resultado <- data.frame(
  analisis = "Principal: cortes de 30, 120 y 300 s",
  n = nrow(principal),
  media_D = mean(principal$D),
  ic_inf = ic[1],
  ic_sup = ic[2],
  p_valor = p_permutacion(principal$D)
)

por_corte <- pares %>%
  group_by(outage_s) %>%
  group_modify(~ {
    limites <- ic_bootstrap(.x$D)
    data.frame(n = nrow(.x), media_D = mean(.x$D), ic_inf = limites[1], ic_sup = limites[2])
  }) %>%
  ungroup()

print(as.data.frame(resumen), digits = 4)
print(resultado, digits = 4)
print(as.data.frame(por_corte), digits = 4)

write.csv(resumen, file.path(ruta, "resumen_por_corte.csv"), row.names = FALSE)
write.csv(bind_rows(resultado, por_corte %>%
  transmute(analisis = paste("Secundario: corte de", outage_s, "s"), n, media_D, ic_inf, ic_sup)),
  file.path(ruta, "resultado_principal.csv"), row.names = FALSE, na = "NA")

dir.create(file.path(ruta, "figures"), showWarnings = FALSE, recursive = TRUE)

p_pares <- ggplot(df, aes(x = treatment, y = tasa_duplicados, group = seed)) +
  geom_line(colour = "grey60") +
  geom_point(size = 1.8) +
  facet_wrap(~ outage_s, nrow = 1, labeller = as_labeller(function(x) paste("Corte de", x, "s"))) +
  labs(
    title = "Descuentos duplicados por cada 1.000 solicitudes",
    subtitle = "Prueba del simulador con datos ficticios. Cada l\u00ednea une las dos ejecuciones de una semilla",
    x = "Pol\u00edtica",
    y = "Duplicados por 1.000 solicitudes"
  ) +
  theme_bw(base_size = 12)

ggsave(file.path(ruta, "figures", "duplicados_por_corte.png"), p_pares, width = 10, height = 5, dpi = 150)
