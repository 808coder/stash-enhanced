import React from "react";
import { Button } from "react-bootstrap";
import { useIntl } from "react-intl";
import { faMagnifyingGlass } from "@fortawesome/free-solid-svg-icons";
import { Icon } from "src/components/Shared/Icon";

interface IPerformerAliasList {
  aliases: string[];
  onSearch: (alias: string) => void;
}

/** Like AliasList, with a button per alias to find scenes that mention it. */
export const PerformerAliasList: React.FC<IPerformerAliasList> = ({
  aliases,
  onSearch,
}) => {
  const intl = useIntl();

  if (!aliases.length) {
    return null;
  }

  const title = intl.formatMessage({ id: "alias_matches.find" });

  return (
    <div className="performer-alias-list">
      {aliases.map((alias, i) => (
        <React.Fragment key={alias}>
          <span className="alias-head">{alias}</span>
          <Button
            className="minimal alias-search-button"
            title={title}
            aria-label={`${title}: ${alias}`}
            onClick={() => onSearch(alias)}
          >
            <Icon icon={faMagnifyingGlass} />
          </Button>
          {i < aliases.length - 1 && <span className="alias-head">, </span>}
        </React.Fragment>
      ))}
    </div>
  );
};
