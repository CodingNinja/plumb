import React from "react";

type Props = { title: string };

/** A heading. */
export function Heading({ title }: Props) {
  return <h1 className="x">{title}</h1>;
}

export const Card: React.FC<Props> = (props) => {
  return (
    <div>
      <Heading title={props.title} />
    </div>
  );
};

export default class Page extends React.Component<Props> {
  render() {
    return <Card title="a" />;
  }
}
