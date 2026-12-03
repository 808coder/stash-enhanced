import React, { useMemo, useState } from "react";
import { Button, Card, Form, Table } from "react-bootstrap";
import { FormattedMessage, FormattedNumber, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { useConfigureUISetting } from "src/core/StashService";
import { useConfigurationContext } from "src/hooks/Config";
import { useToast } from "src/hooks/Toast";
import { ListFilterModel } from "src/models/list-filter/filter";
import {
  ModifierCriterion,
  CriterionValue,
} from "src/models/list-filter/criteria/criterion";
import { CriterionType } from "src/models/list-filter/types";
import NavUtils from "src/utils/navigation";
import { useTitleProps } from "src/hooks/title";
import { Helmet } from "react-helmet";
import { ErrorMessage } from "../Shared/ErrorMessage";
import { FileSize } from "../Shared/FileSize";
import { LoadingIndicator } from "../Shared/LoadingIndicator";
import {
  getStorageReportConfig,
  IStorageReportConfig,
  matchCodecs,
  parseCodecList,
  resolutionTiers,
  storageReportConfigKey,
} from "./config";

const groupPageSize = 20;

// All queries bypass the cache: the report is computed when the page opens,
// so scenes deleted from a linked list don't leave stale numbers.
const mbps = 1000000;

interface ICriterionSpec {
  type: CriterionType;
  modifier: GQL.CriterionModifier;
  value: CriterionValue;
}

// Builds the scene list filter a report row links to. The row's numbers are
// computed with the same filter.
function makeSceneFilter(specs: ICriterionSpec[]) {
  const filter = new ListFilterModel(GQL.FilterMode.Scenes, undefined);
  for (const s of specs) {
    const c = filter.makeCriterion(s.type) as ModifierCriterion<CriterionValue>;
    c.modifier = s.modifier;
    c.value = s.value;
    filter.criteria.push(c);
  }
  return filter;
}

// Bitrate above zero (zero means unknown) and below the threshold.
function bitrateBelow(thresholdMbps: number): ICriterionSpec {
  return {
    type: "bitrate",
    modifier: GQL.CriterionModifier.Between,
    value: {
      value: 1,
      value2: Math.max(1, Math.round(thresholdMbps * mbps) - 1),
    },
  };
}

const SceneTotalsRow: React.FC<{
  label: React.ReactNode;
  extra?: React.ReactNode;
  filter: ListFilterModel;
}> = ({ label, extra, filter }) => {
  const { data, loading, error } = GQL.useStorageSceneTotalsQuery({
    fetchPolicy: "network-only",
    variables: {
      scene_filter: filter.makeFilter() as GQL.SceneFilterType,
    },
  });

  const url = `/scenes?${filter.makeQueryParameters()}`;
  const count = data?.findScenes.count;

  function renderValue(v: React.ReactNode) {
    if (error) return <span className="text-danger">{error.message}</span>;
    if (loading || !data) return "…";
    return v;
  }

  return (
    <tr className={count === 0 ? "text-muted" : undefined}>
      <td>
        <Link to={url}>{label}</Link>
      </td>
      {extra !== undefined && <td className="text-right">{extra}</td>}
      <td className="text-right">
        {renderValue(<FormattedNumber value={count ?? 0} />)}
      </td>
      <td className="text-right">
        {renderValue(<FileSize size={data?.findScenes.filesize ?? 0} />)}
      </td>
    </tr>
  );
};

function groupScenesUrl(
  groupBy: GQL.StorageGroupBy,
  group: GQL.StorageGroup
): string {
  const named = { id: group.group_id, name: group.name };
  switch (groupBy) {
    case GQL.StorageGroupBy.Studio:
      return NavUtils.makeStudioScenesUrl(named);
    case GQL.StorageGroupBy.Performer:
      return NavUtils.makePerformerScenesUrl(named);
    case GQL.StorageGroupBy.Tag:
      return NavUtils.makeTagScenesUrl(named);
  }
}

const GroupTable: React.FC<{
  groupBy: GQL.StorageGroupBy;
  title: string;
}> = ({ groupBy, title }) => {
  const intl = useIntl();
  const [limit, setLimit] = useState(groupPageSize);
  const [hideMale, setHideMale] = useState(false);
  const isPerformer = groupBy === GQL.StorageGroupBy.Performer;

  const { data, previousData, loading, error } = GQL.useStorageByGroupQuery({
    fetchPolicy: "network-only",
    variables: {
      group_by: groupBy,
      limit,
      exclude_male_performers: isPerformer && hideMale,
    },
  });

  // keep the rows while "show more" loads
  const result = (data ?? previousData)?.storageByGroup;

  function renderBody() {
    if (error) return <ErrorMessage error={error.message} />;
    if (!result) return <LoadingIndicator inline small />;
    if (result.items.length === 0) {
      return (
        <p className="text-muted">
          <FormattedMessage id="storage_report.no_scenes" />
        </p>
      );
    }

    return (
      <>
        <Table size="sm" striped className="storage-report-table">
          <thead>
            <tr>
              <th>
                <FormattedMessage id="name" />
              </th>
              <th className="text-right">
                <FormattedMessage id="storage_report.total_size" />
              </th>
              <th className="text-right">
                <FormattedMessage id="scenes" />
              </th>
              <th className="text-right">
                <FormattedMessage id="storage_report.average_size" />
              </th>
            </tr>
          </thead>
          <tbody>
            {result.items.map((g) => (
              <tr key={g.group_id}>
                <td>
                  <Link to={groupScenesUrl(groupBy, g)}>{g.name}</Link>
                </td>
                <td className="text-right">
                  <FileSize size={g.size} />
                </td>
                <td className="text-right">
                  <FormattedNumber value={g.scene_count} />
                </td>
                <td className="text-right">
                  <FileSize size={g.size / Math.max(1, g.scene_count)} />
                </td>
              </tr>
            ))}
          </tbody>
        </Table>
        <div className="storage-report-table-footer">
          <span className="text-muted">
            <FormattedMessage
              id="storage_report.showing"
              values={{ shown: result.items.length, total: result.count }}
            />
          </span>
          {result.items.length < result.count && (
            <Button
              size="sm"
              variant="secondary"
              disabled={loading}
              onClick={() => setLimit(limit + groupPageSize)}
            >
              <FormattedMessage id="storage_report.show_more" />
            </Button>
          )}
        </div>
      </>
    );
  }

  return (
    <div className="storage-report-group">
      <div className="storage-report-group-heading">
        <h5>{title}</h5>
        {isPerformer && (
          <Form.Check
            type="switch"
            id="storage-report-hide-male"
            checked={hideMale}
            onChange={() => setHideMale(!hideMale)}
            label={intl.formatMessage({ id: "hide_male_performers" })}
          />
        )}
      </div>
      {renderBody()}
      {groupBy !== GQL.StorageGroupBy.Studio && (
        <p className="text-muted small">
          <FormattedMessage
            id={
              isPerformer
                ? "storage_report.multi_performer_note"
                : "storage_report.multi_tag_note"
            }
          />
        </p>
      )}
    </div>
  );
};

const LowBitrateSection: React.FC<{
  config: IStorageReportConfig;
  onSave: (thresholds: Record<string, number>) => Promise<void>;
}> = ({ config, onSave }) => {
  const intl = useIntl();
  const [editing, setEditing] = useState<Record<string, string>>();

  function tierLabel(id: string) {
    return intl.formatMessage({ id: `storage_report.tiers.${id}` });
  }

  async function save() {
    if (!editing) return;
    const thresholds: Record<string, number> = {};
    for (const tier of resolutionTiers) {
      const v = Number.parseFloat(editing[tier.id].replace(",", "."));
      thresholds[tier.id] =
        Number.isFinite(v) && v > 0 ? v : config.bitrateThresholds[tier.id];
    }
    await onSave(thresholds);
    setEditing(undefined);
  }

  function renderThreshold(tierID: string) {
    if (!editing) {
      return (
        <>
          {"< "}
          <FormattedNumber value={config.bitrateThresholds[tierID]} />
          {" Mbit/s"}
        </>
      );
    }
    return (
      <Form.Control
        size="sm"
        className="storage-report-threshold text-input"
        inputMode="decimal"
        value={editing[tierID]}
        onChange={(e) => setEditing({ ...editing, [tierID]: e.target.value })}
      />
    );
  }

  return (
    <section className="storage-report-section">
      <div className="storage-report-section-heading">
        <h4>
          <FormattedMessage id="storage_report.low_bitrate.title" />
        </h4>
        {editing ? (
          <div>
            <Button
              size="sm"
              variant="secondary"
              className="mr-2"
              onClick={() => setEditing(undefined)}
            >
              <FormattedMessage id="actions.cancel" />
            </Button>
            <Button size="sm" variant="primary" onClick={() => save()}>
              <FormattedMessage id="actions.save" />
            </Button>
          </div>
        ) : (
          <Button
            size="sm"
            variant="secondary"
            onClick={() =>
              setEditing(
                Object.fromEntries(
                  resolutionTiers.map((t) => [
                    t.id,
                    String(config.bitrateThresholds[t.id]),
                  ])
                )
              )
            }
          >
            <FormattedMessage id="storage_report.low_bitrate.edit" />
          </Button>
        )}
      </div>
      <p className="text-muted">
        <FormattedMessage id="storage_report.low_bitrate.description" />
      </p>
      <Table size="sm" striped className="storage-report-table">
        <thead>
          <tr>
            <th>
              <FormattedMessage id="resolution" />
            </th>
            <th className="text-right">
              <FormattedMessage id="storage_report.low_bitrate.threshold" />
            </th>
            <th className="text-right">
              <FormattedMessage id="scenes" />
            </th>
            <th className="text-right">
              <FormattedMessage id="storage_report.total_size" />
            </th>
          </tr>
        </thead>
        <tbody>
          {resolutionTiers.map((tier) => (
            <SceneTotalsRow
              key={tier.id}
              label={tierLabel(tier.id)}
              extra={renderThreshold(tier.id)}
              filter={makeSceneFilter([
                {
                  type: "resolution",
                  modifier: tier.modifier as GQL.CriterionModifier,
                  value: tier.resolution,
                },
                bitrateBelow(config.bitrateThresholds[tier.id]),
              ])}
            />
          ))}
          <SceneTotalsRow
            label={intl.formatMessage({
              id: "storage_report.low_bitrate.missing_metadata",
            })}
            extra=""
            filter={makeSceneFilter([
              {
                type: "bitrate",
                modifier: GQL.CriterionModifier.Equals,
                value: { value: 0, value2: undefined },
              },
            ])}
          />
        </tbody>
      </Table>
    </section>
  );
};

const OutdatedCodecsSection: React.FC<{
  config: IStorageReportConfig;
  onSave: (codecs: string[]) => Promise<void>;
}> = ({ config, onSave }) => {
  const [editing, setEditing] = useState<string>();
  const { data, loading, error } = GQL.useSceneVideoCodecsQuery({
    fetchPolicy: "network-only",
  });

  const codecs = useMemo(
    () => matchCodecs(data?.sceneVideoCodecs ?? [], config.outdatedCodecs),
    [data, config.outdatedCodecs]
  );

  async function save() {
    if (editing === undefined) return;
    await onSave(parseCodecList(editing));
    setEditing(undefined);
  }

  function renderTable() {
    if (error) return <ErrorMessage error={error.message} />;
    if (loading) return <LoadingIndicator inline small />;
    if (codecs.length === 0) {
      return (
        <p className="text-muted">
          <FormattedMessage id="storage_report.outdated_codecs.none" />
        </p>
      );
    }

    return (
      <Table size="sm" striped className="storage-report-table">
        <thead>
          <tr>
            <th>
              <FormattedMessage id="video_codec" />
            </th>
            <th className="text-right">
              <FormattedMessage id="scenes" />
            </th>
            <th className="text-right">
              <FormattedMessage id="storage_report.total_size" />
            </th>
          </tr>
        </thead>
        <tbody>
          {codecs.map((codec) => (
            <SceneTotalsRow
              key={codec}
              label={codec}
              filter={makeSceneFilter([
                {
                  type: "video_codec",
                  modifier: GQL.CriterionModifier.Equals,
                  value: codec,
                },
              ])}
            />
          ))}
        </tbody>
      </Table>
    );
  }

  return (
    <section className="storage-report-section">
      <div className="storage-report-section-heading">
        <h4>
          <FormattedMessage id="storage_report.outdated_codecs.title" />
        </h4>
        {editing === undefined && (
          <Button
            size="sm"
            variant="secondary"
            onClick={() => setEditing(config.outdatedCodecs.join(", "))}
          >
            <FormattedMessage id="storage_report.outdated_codecs.edit" />
          </Button>
        )}
      </div>
      <p className="text-muted">
        <FormattedMessage id="storage_report.outdated_codecs.description" />
      </p>
      {editing !== undefined ? (
        <div className="storage-report-codec-edit">
          <Form.Control
            size="sm"
            className="text-input"
            value={editing}
            onChange={(e) => setEditing(e.target.value)}
          />
          <Form.Text className="text-muted">
            <FormattedMessage id="storage_report.outdated_codecs.edit_hint" />
          </Form.Text>
          <div className="mt-2">
            <Button
              size="sm"
              variant="secondary"
              className="mr-2"
              onClick={() => setEditing(undefined)}
            >
              <FormattedMessage id="actions.cancel" />
            </Button>
            <Button size="sm" variant="primary" onClick={() => save()}>
              <FormattedMessage id="actions.save" />
            </Button>
          </div>
        </div>
      ) : (
        <p className="small">
          {config.outdatedCodecs.map((c) => (
            <code key={c} className="mr-2">
              {c}
            </code>
          ))}
        </p>
      )}
      {renderTable()}
    </section>
  );
};

export const StorageReport: React.FC = () => {
  const intl = useIntl();
  const Toast = useToast();
  const { configuration } = useConfigurationContext();
  const [saveUISetting] = useConfigureUISetting();

  const config = getStorageReportConfig(configuration.ui);
  const titleProps = useTitleProps({ id: "storage_report.title" });

  async function saveConfig(next: IStorageReportConfig) {
    try {
      await saveUISetting({
        variables: { key: storageReportConfigKey, value: next },
      });
    } catch (e) {
      Toast.error(e);
    }
  }

  return (
    <Card id="storage-report" className="col mx-auto">
      <Helmet {...titleProps} />
      <div className="storage-report-heading">
        <h3>
          <FormattedMessage id="storage_report.title" />
        </h3>
        <Link to="/stats">
          <FormattedMessage id="storage_report.back_to_stats" />
        </Link>
      </div>

      <section className="storage-report-section">
        <h4>
          <FormattedMessage id="storage_report.space_by.title" />
        </h4>
        <p className="text-muted">
          <FormattedMessage id="storage_report.space_by.description" />
        </p>
        <div className="storage-report-groups">
          <GroupTable
            groupBy={GQL.StorageGroupBy.Studio}
            title={intl.formatMessage({ id: "studios" })}
          />
          <GroupTable
            groupBy={GQL.StorageGroupBy.Performer}
            title={intl.formatMessage({ id: "performers" })}
          />
          <GroupTable
            groupBy={GQL.StorageGroupBy.Tag}
            title={intl.formatMessage({ id: "tags" })}
          />
        </div>
      </section>

      <LowBitrateSection
        config={config}
        onSave={(bitrateThresholds) =>
          saveConfig({ ...config, bitrateThresholds })
        }
      />

      <OutdatedCodecsSection
        config={config}
        onSave={(outdatedCodecs) => saveConfig({ ...config, outdatedCodecs })}
      />
    </Card>
  );
};

export default StorageReport;
