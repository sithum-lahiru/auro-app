import { SelectableCard } from "@astryxdesign/core/SelectableCard";
import { SelectableCardGroup } from "@astryxdesign/core/SelectableCardGroup";
import { Text } from "@astryxdesign/core/Text";
import { StatusMark, type StatusTone } from "./StatusMark";

export type StatusCard<T extends string> = {
  value: T;
  label: string;
  tone: StatusTone;
  count: number;
};

export type StatusCardsProps<T extends string> = {
  label: string;
  cards: StatusCard<T>[];
  value: T;
  onChange: (value: T) => void;
};

/** One card per status with its count. Choosing one filters the table below. */
export function StatusCards<T extends string>(props: StatusCardsProps<T>) {
  return (
    <SelectableCardGroup
      label={props.label}
      isLabelHidden
      value={props.value}
      onChange={(value) => {
        const card = props.cards.find((one) => one.value === value);
        if (card) props.onChange(card.value);
      }}
    >
      {props.cards.map((card) => (
        <SelectableCard
          key={card.value}
          value={card.value}
          label={`${card.label}, ${card.count}`}
          padding={3}
          width={184}
        >
          <span className="flex flex-col gap-1">
            <StatusMark tone={card.tone} label={card.label} />
            <Text type="large" size="2xl" weight="semibold" hasTabularNumbers>
              {card.count}
            </Text>
          </span>
        </SelectableCard>
      ))}
    </SelectableCardGroup>
  );
}
