"use client";

import { IconUpload, IconX } from "@tabler/icons-react";
import { useCallback, useRef, useState } from "react";
import { useDropzone } from "react-dropzone";

import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

const MAX_BYTES = 5 * 1024 * 1024;
const ACCEPT = {
  "image/jpeg": [".jpg", ".jpeg"],
  "image/png": [".png"],
  "image/webp": [".webp"],
  "image/gif": [".gif"],
};

export function AvatarUploader({
  onFile,
  onClear,
  hasUpload,
}: {
  onFile: (file: File, previewUrl: string) => void;
  onClear?: () => void;
  hasUpload?: boolean;
}) {
  const t = useT();
  const [error, setError] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  const handleFiles = useCallback(
    (files: File[]) => {
      const file = files[0];
      if (!file) return;
      if (!file.type.startsWith("image/")) {
        setError(t("onboarding.notImage"));
        return;
      }
      if (file.size > MAX_BYTES) {
        setError(t("onboarding.tooBig"));
        return;
      }
      setError(null);
      const url = URL.createObjectURL(file);
      onFile(file, url);
    },
    [onFile, t],
  );

  const { getRootProps, getInputProps, isDragActive } = useDropzone({
    multiple: false,
    noClick: true,
    accept: ACCEPT,
    maxSize: MAX_BYTES,
    onDrop: handleFiles,
    onDropRejected: () =>
      setError(t("onboarding.badFile")),
  });

  return (
    <div className="w-full space-y-2">
      <div
        {...getRootProps()}
        className={cn(
          "relative cursor-pointer rounded-xl border border-dashed border-glitch-border bg-glitch-surface/60 p-5 transition-colors",
          isDragActive && "border-glitch-accent bg-glitch-accent/5",
        )}
      >
        <input
          {...getInputProps()}
          ref={inputRef}
          className="sr-only"
          aria-label={t("onboarding.uploadLabel")}
        />
        <button
          type="button"
          onClick={() => inputRef.current?.click()}
          className="flex w-full flex-col items-center gap-2 text-center focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          <IconUpload className="size-6 text-glitch-accent" aria-hidden />
          <span className="text-sm font-medium text-glitch-text">
            {t("onboarding.upload")}
          </span>
          <span className="text-xs text-glitch-muted">
            {t("onboarding.uploadHint")}
          </span>
        </button>
      </div>
      {hasUpload && onClear && (
        <button
          type="button"
          onClick={onClear}
          className="inline-flex items-center gap-1 text-xs text-glitch-muted hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          <IconX className="size-3.5" aria-hidden />
          {t("onboarding.removeUpload")}
        </button>
      )}
      {error && (
        <p className="text-sm text-destructive" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}
