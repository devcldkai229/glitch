# Elasticsearch for GLITCH Search (GL-ADR-008, GL-ADR-029) with the ICU
# analysis plugin: icu_tokenizer + icu_folding give Vietnamese word
# boundaries and accent folding ("hạn chót" ~ "han chot").
# Without ICU, search falls back to standard + asciifolding (see es-init).
ARG ES_VERSION=8.17.4
FROM docker.elastic.co/elasticsearch/elasticsearch:${ES_VERSION}
RUN bin/elasticsearch-plugin install --batch analysis-icu
