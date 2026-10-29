"use client";

import { IconUpload, IconX } from "@tabler/icons-react";
import { useCallback, useRef, useState } from "react";
import { useDropzone } from "react-dropzone";

import { cn } from "@/lib/utils";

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
  const [error, setError] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  const handleFiles = useCallback(
    (files: File[]) => {
      const file = files[0];
      if (!file) return;
      if (!file.type.startsWith("image/")) {
        setError("Choose an image file (JPG, PNG, WebP, or GIF).");
        return;
      }
      if (file.size > MAX_BYTES) {
        setError("Image must be 5 MB or smaller.");
        return;
      }
      setError(null);
      const url = URL.createObjectURL(file);
      onFile(file, url);
    },
    [onFile],
  );

  const { getRootProps, getInputProps, isDragActive } = useDropzone({
    multiple: false,
    noClick: true,
    accept: ACCEPT,
    maxSize: MAX_BYTES,
    onDrop: handleFiles,
    onDropRejected: () =>
      setError("Could not use that file. Check type and size (max 5 MB)."),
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
          aria-label="Upload avatar image"
        />
        <button
          type="button"
          onClick={() => inputRef.current?.click()}
          className="flex w-full flex-col items-center gap-2 text-center focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          <IconUpload className="size-6 text-glitch-accent" aria-hidden />
          <span className="text-sm font-medium text-glitch-text">
            Upload your own image
          </span>
          <span className="text-xs text-glitch-muted">
            Drag and drop or click · JPG, PNG, WebP · max 5 MB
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
          Remove uploaded image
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
