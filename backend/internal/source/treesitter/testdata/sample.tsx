import React from "react";

/** Props for the badge. */
export interface BadgeProps {
  label: string;
}

/** A small badge. */
export function Badge({ label }: BadgeProps) {
  return <span className="badge">{label}</span>;
}

const Inner = () => <div />;

export default class Panel extends React.Component<BadgeProps> {
  render() {
    return <Badge label={this.props.label} />;
  }
}
