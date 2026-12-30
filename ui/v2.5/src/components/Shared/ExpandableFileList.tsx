import React, { useState } from "react";
import { Button } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";

const initialCount = 5;

// A list of files in a dialog. Shows the first few of the list items passed as
// children, and the rest on demand.
export const ExpandableFileList: React.FC<React.PropsWithChildren<unknown>> = ({
  children,
}) => {
  const intl = useIntl();
  const [expanded, setExpanded] = useState(false);

  const items = React.Children.toArray(children);
  const hiddenCount = expanded ? 0 : items.length - initialCount;

  return (
    <ul className={`expandable-file-list ${expanded ? "expanded" : ""}`}>
      {hiddenCount > 0 ? items.slice(0, initialCount) : items}
      {hiddenCount > 0 && (
        <li className="show-more">
          <Button variant="link" onClick={() => setExpanded(true)}>
            <FormattedMessage
              values={{
                count: hiddenCount,
                singularEntity: intl.formatMessage({ id: "file" }),
                pluralEntity: intl.formatMessage({ id: "files" }),
              }}
              id="dialogs.delete_object_overflow"
            />
          </Button>
        </li>
      )}
    </ul>
  );
};
