import React, { useState } from "react";
import { FormattedMessage, useIntl } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import { useConfigurationContext } from "src/hooks/Config";
import { ExpandableFileList } from "./ExpandableFileList";
import { LoadingIndicator } from "./LoadingIndicator";

// State of the option to delete sidecar files in a delete dialog, and the
// files it affects. offered is false if the dialog doesn't have the option.
export function useSidecarFiles(
  selection: GQL.FindSidecarFilesInput,
  offered: boolean
) {
  const { configuration: config } = useConfigurationContext();

  const [checked, setChecked] = useState(
    config?.defaults.deleteSidecarFiles ?? false
  );

  const available = offered && !!config?.general.sidecarFileExtensions.length;
  const active = available && checked;

  const { data, loading, error } = GQL.useFindSidecarFilesQuery({
    variables: { input: selection },
    skip: !active,
    // files on disk can change at any time
    fetchPolicy: "network-only",
  });
  const files = active && !loading ? data?.findSidecarFiles : undefined;

  return {
    // whether to show the checkbox
    available,
    checked,
    setChecked,
    // whether sidecar files are to be deleted
    active,
    files,
    // the user must see the files before they can be deleted
    pending: active && !files,
    error,
  };
}

const KeptFile: React.FC<{ file: GQL.KeptSidecarFile }> = ({ file }) => {
  if (file.reason === GQL.SidecarKeepReason.Tracked) {
    return (
      <FormattedMessage
        id="dialogs.sidecar_file_tracked"
        values={{ file: file.path }}
      />
    );
  }

  // the video is always in the same folder
  const video = file.used_by?.split(/[\\/]/).pop();
  return (
    <FormattedMessage
      id="dialogs.sidecar_file_used_by"
      values={{ file: file.path, video }}
    />
  );
};

export const SidecarFilesPreview: React.FC<{
  sidecarFiles: ReturnType<typeof useSidecarFiles>;
}> = ({ sidecarFiles: { active, files, error } }) => {
  const intl = useIntl();
  const { configuration: config } = useConfigurationContext();

  if (!active) return null;

  if (error) {
    return <div className="alert alert-danger text-break">{error.message}</div>;
  }

  if (!files) return <LoadingIndicator small />;

  if (!files.delete.length && !files.keep.length) {
    return (
      <p className="text-muted">
        <FormattedMessage id="dialogs.sidecar_files_none" />
      </p>
    );
  }

  return (
    <>
      {files.delete.length > 0 && (
        <div className="delete-dialog alert alert-danger text-break">
          <p className="font-weight-bold">
            <FormattedMessage
              id={
                config?.general.deleteTrashPath
                  ? "dialogs.delete_alert_to_trash"
                  : "dialogs.delete_alert"
              }
              values={{
                count: files.delete.length,
                singularEntity: intl.formatMessage({ id: "sidecar_file" }),
                pluralEntity: intl.formatMessage({ id: "sidecar_files" }),
              }}
            />
          </p>
          <ExpandableFileList>
            {files.delete.map((path) => (
              <li key={path}>{path}</li>
            ))}
          </ExpandableFileList>
        </div>
      )}
      {files.keep.length > 0 && (
        <div className="delete-dialog alert alert-secondary text-break">
          <p className="font-weight-bold">
            <FormattedMessage
              id="dialogs.sidecar_files_kept"
              values={{ count: files.keep.length }}
            />
          </p>
          <ExpandableFileList>
            {files.keep.map((file) => (
              <li key={file.path}>
                <KeptFile file={file} />
              </li>
            ))}
          </ExpandableFileList>
        </div>
      )}
    </>
  );
};
