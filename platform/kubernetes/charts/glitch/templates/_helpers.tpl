{{/* Common labels for a unit: service name + unit (api, outbox-relay, ...). */}}
{{- define "glitch.labels" -}}
app.kubernetes.io/name: {{ .svc }}
app.kubernetes.io/component: {{ .unit }}
app.kubernetes.io/part-of: glitch
app.kubernetes.io/managed-by: {{ .root.Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .root.Chart.Name .root.Chart.Version }}
{{- end -}}

{{- define "glitch.selector" -}}
app.kubernetes.io/name: {{ .svc }}
app.kubernetes.io/component: {{ .unit }}
{{- end -}}

{{/* Resource name: the api keeps the bare service name (cluster DNS = Compose names). */}}
{{- define "glitch.unitName" -}}
{{- if eq .unit "api" }}{{ .svc }}{{ else }}{{ printf "%s-%s" .svc .unit }}{{ end -}}
{{- end -}}

{{- define "glitch.image" -}}
{{ printf "%s/%s:%s" .root.Values.global.imageRegistry .svc .root.Values.global.imageTag }}
{{- end -}}

{{/* Pod-level hardening shared by Deployments and Jobs. */}}
{{- define "glitch.podSecurity" -}}
automountServiceAccountToken: false
securityContext:
  runAsNonRoot: true
  runAsUser: 65532
  runAsGroup: 65532
  fsGroup: 65532
  seccompProfile:
    type: RuntimeDefault
{{- end -}}

{{- define "glitch.containerSecurity" -}}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities:
    drop: ["ALL"]
{{- end -}}

{{/* Env: global non-secret values, per-service values, then the service Secret. */}}
{{- define "glitch.env" -}}
envFrom:
  - secretRef:
      name: {{ .svc }}-env
env:
  {{- range $k, $v := .root.Values.global.env }}
  - name: {{ $k }}
    value: {{ $v | quote }}
  {{- end }}
  {{- range $k, $v := (default (dict) .cfg.env) }}
  - name: {{ $k }}
    value: {{ $v | quote }}
  {{- end }}
  - name: PORT
    value: {{ .cfg.port | quote }}
{{- end -}}
